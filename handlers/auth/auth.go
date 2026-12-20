package authhandler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/pquerna/otp/totp"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/jobs"
	"app/models"
	"app/services"
	"app/services/logintoken"
	"app/services/passkeys"
)

const (
	SessionTwoFactorUserID        = "two_factor_pending_user_id"
	SessionTwoFactorRemember      = "two_factor_pending_remember"
	SessionImpersonatorID         = "impersonator_id"
	SessionPendingLoginEmail      = "passwordless_pending_email"
	SessionPendingLoginRemember   = "passwordless_pending_remember"
	SessionPasskeyLogin           = "passkey_login_session"
)

type RequestTokenForm struct {
	Email          string `json:"email"`
	Remember       bool   `json:"remember"`
	TurnstileToken string `json:"turnstile_token"`
}

func (f *RequestTokenForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
	)
}

type ResendTokenForm struct {
	Email string `json:"email"`
}

func (f *ResendTokenForm) Rules() validation.Rules {
	return validation.For(f)
}

type VerifyTokenForm struct {
	Email    string `json:"email"`
	Token    string `json:"token"`
	Remember bool   `json:"remember"`
}

func (f *VerifyTokenForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
	)
}

type PasskeyLoginVerifyForm struct {
	Credential string `json:"credential"`
	Remember   bool   `json:"remember"`
}

func (f *PasskeyLoginVerifyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Credential, rule.Required),
	)
}

type TwoFactorForm struct {
	Code         string `json:"code"`
	RecoveryCode string `json:"recovery_code"`
}

func (f *TwoFactorForm) Rules() validation.Rules {
	return validation.For(f)
}

func Create(r *web.Request) *web.Response {
	svc := services.From(r)
	bcfg := svc.ResolveConfig(r)

	var turnstileSiteKey any
	if bcfg.Turnstile.Enabled && strings.TrimSpace(bcfg.Turnstile.SiteKey) != "" {
		turnstileSiteKey = bcfg.Turnstile.SiteKey
	}

	pendingEmail, _ := r.Session().Get(SessionPendingLoginEmail).(string)
	pendingRemember, _ := r.Session().Get(SessionPendingLoginRemember).(bool)
	cooldown := 0
	if pendingEmail != "" {
		cooldown = logintoken.RemainingCooldown(r, pendingEmail)
	}

	return inertia.Render("auth/login", inertia.Props{
		"status":           r.Session().Get("status"),
		"turnstileSiteKey": turnstileSiteKey,
		"pendingEmail":     pendingEmail,
		"pendingRemember":  pendingRemember,
		"resendCooldown":   cooldown,
		"passkeysEnabled":  true,
	})
}

// RequestToken validates the email + Turnstile challenge, enforces rate limits,
// issues an 8-character alphanumeric token, and emails it in the body (never the subject).
func RequestToken(r *web.Request) *web.Response {
	form, err := r.Validate[RequestTokenForm]()
	if err != nil {
		return web.Fail(err)
	}

	svc := services.From(r)
	bcfg := svc.ResolveConfig(r)
	email := strings.TrimSpace(strings.ToLower(form.Email))
	ip := clientIP(r)

	verifyTurnstile := svc.TurnstileVerifyFunc
	if verifyTurnstile != nil {
		if err := verifyTurnstile(r, bcfg.Turnstile, form.TurnstileToken, ip); err != nil {
			return web.Back().WithInput().WithError("turnstile_token", err.Error())
		}
	}

	if err := logintoken.CheckRateLimit(r, email, ip); err != nil {
		return web.Back().WithInput().WithError("email", err.Error())
	}

	if err := sendCodeIfUserExists(r, email); err != nil {
		slog.ErrorContext(r, "failed to send passwordless login email", "email", email, "error", err)
		return web.Back().WithInput().WithError("email", "Unable to send the sign-in email. Please verify SMTP settings under System Settings.")
	}

	logintoken.RecordSend(r, email, ip, bcfg.LoginAuth.ResendCooldownSeconds)
	r.Session().Put(SessionPendingLoginEmail, email)
	r.Session().Put(SessionPendingLoginRemember, form.Remember)

	return web.Redirect("/login").With("status", "If an account exists for that email, we have sent an 8-character sign-in code.")
}

// ResendToken re-issues and re-sends the 8-character token subject to rate limits.
func ResendToken(r *web.Request) *web.Response {
	form, err := r.Validate[ResendTokenForm]()
	if err != nil {
		return web.Fail(err)
	}

	email := strings.TrimSpace(strings.ToLower(form.Email))
	if email == "" {
		email, _ = r.Session().Get(SessionPendingLoginEmail).(string)
	}
	if email == "" {
		return web.Redirect("/login").WithError("email", "Please enter your email address first.")
	}

	svc := services.From(r)
	bcfg := svc.ResolveConfig(r)
	ip := clientIP(r)

	if err := logintoken.CheckRateLimit(r, email, ip); err != nil {
		return web.Redirect("/login").WithError("token", err.Error())
	}

	if err := sendCodeIfUserExists(r, email); err != nil {
		slog.ErrorContext(r, "failed to resend passwordless login email", "email", email, "error", err)
		return web.Redirect("/login").WithError("token", "Unable to resend the sign-in email. Please check SMTP settings.")
	}

	logintoken.RecordSend(r, email, ip, bcfg.LoginAuth.ResendCooldownSeconds)
	r.Session().Put(SessionPendingLoginEmail, email)

	return web.Redirect("/login").With("status", "A fresh 8-character sign-in code has been sent to your email.")
}

// ResetEmail clears the pending passwordless login step so the user can enter a different email.
func ResetEmail(r *web.Request) *web.Response {
	r.Session().Forget(SessionPendingLoginEmail)
	r.Session().Forget(SessionPendingLoginRemember)
	return web.Redirect("/login")
}

// VerifyToken checks the 8-character alphanumeric token and signs the user in.
func VerifyToken(r *web.Request) *web.Response {
	form, err := r.Validate[VerifyTokenForm]()
	if err != nil {
		return web.Fail(err)
	}

	email := strings.TrimSpace(strings.ToLower(form.Email))
	if email == "" {
		email, _ = r.Session().Get(SessionPendingLoginEmail).(string)
	}
	if email == "" {
		return web.Redirect("/login").WithError("email", "Your login session expired. Please enter your email again.")
	}

	remember := form.Remember
	if !remember {
		if sessRem, ok := r.Session().Get(SessionPendingLoginRemember).(bool); ok {
			remember = sessRem
		}
	}

	user, err := logintoken.Verify(r, email, form.Token)
	if err != nil {
		if errors.Is(err, logintoken.ErrInvalidOrExpired) || errors.Is(err, logintoken.ErrTooManyAttempts) {
			return web.Back().WithInput().WithError("token", err.Error())
		}
		return web.Fail(err)
	}

	r.Session().Forget(SessionPendingLoginEmail)
	r.Session().Forget(SessionPendingLoginRemember)

	if user.HasTwoFactorEnabled() {
		r.Session().Put(SessionTwoFactorUserID, strconv.FormatInt(user.ID, 10))
		r.Session().Put(SessionTwoFactorRemember, remember)
		return web.Redirect("/two-factor-challenge")
	}

	if err := auth.Login(r, user, remember); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntended("/dashboard")
}

// PasskeyLoginOptions generates WebAuthn discoverable authentication options
// so a user can sign in with a passkey and bypass the email token & Turnstile.
func PasskeyLoginOptions(r *web.Request) *web.Response {
	wa, err := passkeys.NewWebAuthn(r)
	if err != nil {
		slog.ErrorContext(r, "failed to initialize webauthn", "error", err)
		return web.JSON(map[string]any{"message": "Unable to start passkey sign-in."}).WithStatus(http.StatusInternalServerError)
	}

	assertion, sessData, err := wa.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationPreferred),
	)
	if err != nil {
		slog.ErrorContext(r, "failed to begin discoverable passkey login", "error", err)
		return web.JSON(map[string]any{"message": "Unable to start passkey sign-in."}).WithStatus(http.StatusInternalServerError)
	}

	encoded, err := json.Marshal(sessData)
	if err != nil {
		return web.JSON(map[string]any{"message": "Unable to persist passkey challenge."}).WithStatus(http.StatusInternalServerError)
	}
	r.Session().Put(SessionPasskeyLogin, string(encoded))

	return web.JSON(assertion.Response)
}

// PasskeyLoginVerify validates the WebAuthn assertion and authenticates the user,
// bypassing the email login token and Turnstile flow.
func PasskeyLoginVerify(r *web.Request) *web.Response {
	form, err := r.Validate[PasskeyLoginVerifyForm]()
	if err != nil {
		return web.Back().WithError("passkey", "Invalid passkey response.")
	}

	rawSess, ok := r.Session().Get(SessionPasskeyLogin).(string)
	r.Session().Forget(SessionPasskeyLogin)
	if !ok || rawSess == "" {
		return web.Back().WithError("passkey", "Passkey challenge expired. Please try again.")
	}

	var sessData webauthn.SessionData
	if err := json.Unmarshal([]byte(rawSess), &sessData); err != nil {
		return web.Back().WithError("passkey", "Passkey challenge is invalid. Please try again.")
	}

	parsedResp, err := protocol.ParseCredentialRequestResponseBody(strings.NewReader(form.Credential))
	if err != nil {
		return web.Back().WithError("passkey", "Could not parse passkey response.")
	}

	wa, err := passkeys.NewWebAuthn(r)
	if err != nil {
		return web.Back().WithError("passkey", "Passkey verification is currently unavailable.")
	}

	userHandler := func(rawID, userHandle []byte) (webauthn.User, error) {
		var userID int64
		if len(userHandle) > 0 {
			if uid, err := passkeys.ParseUserHandle(userHandle); err == nil {
				userID = uid
			}
		}
		if userID == 0 {
			pk, err := model.Query[models.Passkey]().
				WhereEq("credential_id", passkeys.EncodeCredentialID(rawID)).
				First(r)
			if err != nil {
				return nil, err
			}
			userID = pk.UserID
		}
		user, err := model.Find[models.User](r, userID)
		if err != nil {
			return nil, err
		}
		return passkeys.LoadWebAuthnUser(r, user)
	}

	validatedUser, cred, err := wa.ValidatePasskeyLogin(userHandler, sessData, parsedResp)
	if err != nil {
		slog.WarnContext(r, "passkey login verification failed", "error", err)
		return web.Back().WithError("passkey", "Passkey verification failed. Please try again or sign in with email.")
	}

	waUser, ok := validatedUser.(*passkeys.WebAuthnUser)
	if !ok {
		return web.Back().WithError("passkey", "Unable to resolve passkey account.")
	}

	if err := passkeys.TouchCredential(r, waUser.User.ID, cred); err != nil {
		slog.WarnContext(r, "failed to update passkey metadata after login", "error", err)
	}

	r.Session().Forget(SessionPendingLoginEmail)
	r.Session().Forget(SessionPendingLoginRemember)
	r.Session().Forget(SessionTwoFactorUserID)
	r.Session().Forget(SessionTwoFactorRemember)

	if err := auth.Login(r, &waUser.User, form.Remember); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntended("/dashboard")
}

func sendCodeIfUserExists(r *web.Request, email string) error {
	user, err := model.Query[models.User]().WhereEq("email", email).First(r)
	if err != nil {
		if db.IsNotFound(err) {
			return nil
		}
		return err
	}

	svc := services.From(r)
	bcfg := svc.ResolveConfig(r)
	ttl := time.Duration(bcfg.LoginAuth.TokenTTLMinutes) * time.Minute

	code, err := logintoken.Issue(r, &user, ttl)
	if err != nil {
		return err
	}

	encToken, err := svc.Vault.EncryptString(code)
	if err != nil {
		return err
	}

	_, err = queue.Dispatch(r, jobs.SendLoginTokenEmail{
		ToEmail:        user.Email,
		UserName:       user.Name,
		EncryptedToken: encToken,
		TTLMinutes:     bcfg.LoginAuth.TokenTTLMinutes,
	})
	return err
}

func clientIP(r *web.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if idx := strings.IndexByte(xff, ','); idx > 0 {
			return strings.TrimSpace(xff[:idx])
		}
		return xff
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func ShowTwoFactorChallenge(r *web.Request) *web.Response {
	if pendingUserID(r) == 0 {
		return web.Redirect("/login")
	}
	return inertia.Render("auth/two-factor-challenge")
}

func VerifyTwoFactor(r *web.Request) *web.Response {
	uid := pendingUserID(r)
	if uid == 0 {
		return web.Redirect("/login")
	}

	form, err := r.Validate[TwoFactorForm]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := model.Find[models.User](r, uid)
	if err != nil {
		if !db.IsNotFound(err) {
			return web.Fail(err)
		}
		r.Session().Forget(SessionTwoFactorUserID)
		r.Session().Forget(SessionTwoFactorRemember)
		return web.Redirect("/login")
	}
	if !user.HasTwoFactorEnabled() {
		r.Session().Forget(SessionTwoFactorUserID)
		r.Session().Forget(SessionTwoFactorRemember)
		return web.Redirect("/login")
	}

	remember, _ := r.Session().Get(SessionTwoFactorRemember).(bool)
	verified := false

	if code := strings.TrimSpace(form.Code); code != "" {
		if totp.Validate(code, user.TwoFactorSecret.Value) {
			verified = true
		} else {
			return web.Back().WithError("code", "The provided two-factor authentication code was invalid.")
		}
	} else if rc := strings.TrimSpace(form.RecoveryCode); rc != "" {
		if user.TwoFactorRecoveryCodes != nil {
			codes := user.TwoFactorRecoveryCodes.Value
			if idx := slices.Index(codes, rc); idx >= 0 {
				codes = slices.Delete(codes, idx, idx+1)
				user.TwoFactorRecoveryCodes.Value = codes
				if err := model.Save(r, &user); err != nil {
					return web.Fail(err)
				}
				verified = true
			}
		}
		if !verified {
			return web.Back().WithError("recovery_code", "The provided two-factor recovery code was invalid.")
		}
	} else {
		return web.Back().WithError("code", "Please enter a valid authentication code or recovery code.")
	}

	r.Session().Forget(SessionTwoFactorUserID)
	r.Session().Forget(SessionTwoFactorRemember)

	if err := auth.Login(r, &user, remember); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntended("/dashboard")
}

func Destroy(r *web.Request) *web.Response {
	r.Session().Forget(SessionImpersonatorID)
	r.Session().Forget(SessionTwoFactorUserID)
	r.Session().Forget(SessionTwoFactorRemember)
	r.Session().Forget(SessionPendingLoginEmail)
	r.Session().Forget(SessionPendingLoginRemember)
	r.Session().Forget(SessionPasskeyLogin)
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/login")
}

func pendingUserID(r *web.Request) int64 {
	raw, ok := r.Session().Get(SessionTwoFactorUserID).(string)
	if !ok || raw == "" {
		return 0
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0
	}
	return id
}
