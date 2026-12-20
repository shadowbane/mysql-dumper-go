package authhandler

import (
	"slices"
	"strconv"
	"strings"

	"github.com/pquerna/otp/totp"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

const (
	SessionTwoFactorUserID   = "two_factor_pending_user_id"
	SessionTwoFactorRemember = "two_factor_pending_remember"
	SessionImpersonatorID    = "impersonator_id"
)

type LoginForm struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (f *LoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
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
	return inertia.Render("auth/login", inertia.Props{
		"status": r.Session().Get("status"),
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[LoginForm]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := model.Query[models.User]().
		WhereEq("email", strings.TrimSpace(strings.ToLower(form.Email))).
		First(r)
	if err != nil {
		if db.IsNotFound(err) {
			return web.Back().
				WithInput().
				WithError("email", "These credentials do not match our records.")
		}
		return web.Fail(err)
	}
	if !hash.Check(form.Password, user.Password) {
		return web.Back().
			WithInput().
			WithError("email", "These credentials do not match our records.")
	}

	if user.HasTwoFactorEnabled() {
		r.Session().Put(SessionTwoFactorUserID, strconv.FormatInt(user.ID, 10))
		r.Session().Put(SessionTwoFactorRemember, form.Remember)
		return web.Redirect("/two-factor-challenge")
	}

	if err := auth.Login(r, &user, form.Remember); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntended("/dashboard")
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
