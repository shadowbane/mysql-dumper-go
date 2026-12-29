package settings

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services/activitylog"
)

type ProfileForm struct {
	Name string `json:"name"`
}

func (f *ProfileForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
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
	user.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, user); err != nil {
		slog.ErrorContext(r, "failed to update profile", "user_id", user.ID, "error", err)
		return web.Back().With("error", "Failed to update profile. Please try again.")
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "account",
		Event:       "profile_updated",
		Description: "Updated account profile",
		SubjectType: "User",
		SubjectID:   user.AuthIdentifier(),
		Properties:  map[string]any{"name": user.Name},
	})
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
	if user != nil {
		activitylog.Record(r, activitylog.Entry{
			LogName:     "account",
			Event:       "account_deleted",
			Description: "Deleted own account " + user.Email,
			SubjectType: "User",
			SubjectID:   user.AuthIdentifier(),
			Causer:      user,
		})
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
	activitylog.Record(r, activitylog.Entry{
		LogName:     "account",
		Event:       "password_updated",
		Description: "Updated account password",
		SubjectType: "User",
		SubjectID:   user.AuthIdentifier(),
	})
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
