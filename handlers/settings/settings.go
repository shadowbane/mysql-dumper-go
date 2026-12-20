package settings

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"
	qrcode "github.com/skip2/go-qrcode"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type ProfileForm struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (f *ProfileForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
	)
}

type PasswordForm struct {
	CurrentPassword      string `json:"current_password"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

func (f *PasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CurrentPassword, rule.Required),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password),
	)
}

type PreferencesForm struct {
	Lang         string `json:"lang"`
	SidebarState *bool  `json:"sidebar_state"`
}

func (f *PreferencesForm) Rules() validation.Rules {
	return validation.For(f)
}

type Confirm2FAForm struct {
	Code string `json:"code"`
}

func (f *Confirm2FAForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required),
	)
}

func EditProfile(r *web.Request) *web.Response {
	return inertia.Render("settings/profile", inertia.Props{
		"status": r.Session().Get("status"),
	})
}

func UpdateProfile(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	form, err := r.Validate[ProfileForm]()
	if err != nil {
		return web.Fail(err)
	}
	user.Name = strings.TrimSpace(form.Name)
	newEmail := strings.TrimSpace(strings.ToLower(form.Email))
	if newEmail != user.Email {
		user.Email = newEmail
		user.EmailVerifiedAt = nil
	}
	user.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, user); err != nil {
		slog.ErrorContext(r, "failed to update profile", "user_id", user.ID, "error", err)
		return web.Back().With("error", "Failed to update profile. Please try again.")
	}
	return web.Back().With("success", "Profile updated successfully.")
}

func DeleteAccount(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, user); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/login").With("success", "Account deleted.")
}

func EditPassword(r *web.Request) *web.Response {
	return inertia.Render("settings/password")
}

func UpdatePassword(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	form, err := r.Validate[PasswordForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !hash.Check(form.CurrentPassword, user.Password) {
		return web.Back().WithError("current_password", "The provided password does not match your current password.")
	}
	if form.PasswordConfirmation != "" && form.Password != form.PasswordConfirmation {
		return web.Back().WithError("password", "The password confirmation does not match.")
	}
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	user.Password = hashed
	user.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, user); err != nil {
		return web.Fail(err)
	}
	return web.Back().With("success", "Password updated successfully.")
}

func UpdatePreferences(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	form, err := r.Validate[PreferencesForm]()
	if err != nil {
		return web.Fail(err)
	}

	cur := models.UserSettings{}
	if user.Settings != nil {
		cur = user.Settings.V
	}
	res := web.Back().With("success", "Preferences saved.")

	if lang := strings.ToLower(strings.TrimSpace(form.Lang)); lang == "en" || lang == "id" {
		cur.Lang = lang
		res = res.WithCookie(&http.Cookie{
			Name:     "locale",
			Value:    lang,
			Path:     "/",
			MaxAge:   365 * 24 * 3600,
			HttpOnly: false,
		})
	}
	if form.SidebarState != nil {
		v := *form.SidebarState
		cur.SidebarState = &v
		val := "false"
		if v {
			val = "true"
		}
		res = res.WithCookie(&http.Cookie{
			Name:     "sidebar_state",
			Value:    val,
			Path:     "/",
			MaxAge:   365 * 24 * 3600,
			HttpOnly: false,
		})
	}

	j := db.NewJSON(cur)
	user.Settings = &j
	user.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, user); err != nil {
		return web.Fail(err)
	}
	return res
}

func ShowTwoFactor(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	return inertia.Render("settings/two-factor", inertia.Props{
		"twoFactorEnabled":      user.HasTwoFactorEnabled(),
		"requiresConfirmation":  true,
		"pendingConfirmation":   user.TwoFactorSecret != nil && user.TwoFactorConfirmedAt == nil,
	})
}

func EnableTwoFactor(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	issuer := config.From(r).App.Name
	if issuer == "" {
		issuer = "MySQL Dumper"
	}
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: user.Email,
	})
	if err != nil {
		return web.Fail(err)
	}

	secret := crypt.NewEncrypted(key.Secret())
	codes := crypt.NewEncrypted(generateRecoveryCodes(8))
	user.TwoFactorSecret = &secret
	user.TwoFactorRecoveryCodes = &codes
	user.TwoFactorConfirmedAt = nil
	user.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, user); err != nil {
		return web.Fail(err)
	}
	return web.Back().With("success", "Two-factor authentication initialized. Please confirm with your authenticator app.")
}

func ConfirmTwoFactor(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	if user.TwoFactorSecret == nil {
		return web.Back().With("error", "Two-factor authentication is not enabled.")
	}
	form, err := r.Validate[Confirm2FAForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !totp.Validate(strings.TrimSpace(form.Code), user.TwoFactorSecret.Value) {
		return web.Back().WithError("code", "The provided two-factor authentication code was invalid.")
	}
	now := time.Now().UTC()
	user.TwoFactorConfirmedAt = &now
	user.UpdatedAt = now
	if err := model.Save(r, user); err != nil {
		return web.Fail(err)
	}
	return web.Back().With("success", "Two-factor authentication confirmed and enabled.")
}

func DisableTwoFactor(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	user.TwoFactorSecret = nil
	user.TwoFactorRecoveryCodes = nil
	user.TwoFactorConfirmedAt = nil
	user.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, user); err != nil {
		return web.Fail(err)
	}
	return web.Back().With("success", "Two-factor authentication disabled.")
}

func TwoFactorQRCode(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	if user.TwoFactorSecret == nil {
		return web.JSON(map[string]any{"svg": "", "url": ""}).WithStatus(http.StatusNotFound)
	}
	issuer := config.From(r).App.Name
	if issuer == "" {
		issuer = "MySQL Dumper"
	}
	otpURL := "otpauth://totp/" + issuer + ":" + user.Email + "?secret=" + user.TwoFactorSecret.Value + "&issuer=" + issuer
	png, err := qrcode.Encode(otpURL, qrcode.Medium, 256)
	if err != nil {
		return web.Fail(err)
	}
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	return web.JSON(map[string]any{
		"svg": `<img src="` + dataURI + `" alt="2FA QR Code" class="h-48 w-48 rounded-md" />`,
		"url": otpURL,
	})
}

func TwoFactorSecretKey(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	if user.TwoFactorSecret == nil {
		return web.JSON(map[string]any{"secretKey": ""}).WithStatus(http.StatusNotFound)
	}
	return web.JSON(map[string]any{
		"secretKey": user.TwoFactorSecret.Value,
	})
}

func RecoveryCodes(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	if user.TwoFactorRecoveryCodes == nil {
		return web.JSON([]string{})
	}
	return web.JSON(user.TwoFactorRecoveryCodes.Value)
}

func RegenerateRecoveryCodes(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	if user.TwoFactorSecret == nil {
		return web.Back().With("error", "Two-factor authentication is not enabled.")
	}
	codes := generateRecoveryCodes(8)
	enc := crypt.NewEncrypted(codes)
	user.TwoFactorRecoveryCodes = &enc
	user.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, user); err != nil {
		return web.Fail(err)
	}
	return web.Back().With("success", "Recovery codes regenerated.")
}

func generateRecoveryCodes(n int) []string {
	out := make([]string, 0, n)
	for range n {
		b := make([]byte, 5)
		_, _ = rand.Read(b)
		raw := strings.ToUpper(hex.EncodeToString(b))
		out = append(out, raw[:5]+"-"+raw[5:])
	}
	return out
}
