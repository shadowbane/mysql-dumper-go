package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

type UserSettings struct {
	Lang         string `json:"lang,omitempty"`
	SidebarState *bool  `json:"sidebar_state,omitempty"`
}

type User struct {
	model.Model

	ID                     int64                       `json:"id"`
	Name                   string                      `json:"name"`
	Email                  string                      `json:"email"`
	EmailVerifiedAt        *time.Time                  `json:"email_verified_at"`
	Password               string                      `json:"-"`
	RememberToken          *string                     `json:"-"`
	Settings               *db.JSON[UserSettings]      `json:"settings"`
	TwoFactorSecret        *crypt.Encrypted[string]    `json:"-"`
	TwoFactorRecoveryCodes *crypt.Encrypted[[]string]  `json:"-"`
	TwoFactorConfirmedAt   *time.Time                  `json:"two_factor_confirmed_at"`
	CreatedAt              time.Time                   `json:"created_at"`
	UpdatedAt              time.Time                   `json:"updated_at"`

	Roles           []Role `json:"roles,omitempty" db:"-"`
	IsAdministrator bool   `json:"is_administrator" db:"-"`
	CanLockBackup   bool   `json:"can_lock_backup" db:"-"`
	CanUnlockBackup bool   `json:"can_unlock_backup" db:"-"`
}

func (User) TableName() string { return "users" }

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

func (u User) HasTwoFactorEnabled() bool {
	return u.TwoFactorSecret != nil && u.TwoFactorConfirmedAt != nil
}

func (u User) PreferredLang(fallback string) string {
	if u.Settings != nil && u.Settings.V.Lang != "" {
		return u.Settings.V.Lang
	}
	return fallback
}

func (u User) PreferredSidebarOpen(fallback bool) bool {
	if u.Settings != nil && u.Settings.V.SidebarState != nil {
		return *u.Settings.V.SidebarState
	}
	return fallback
}

func CurrentUser(ctx context.Context) (*User, bool) {
	u := auth.User[User](ctx)
	if u == nil {
		return nil, false
	}
	return u, true
}

func (u *User) LoadRoles(ctx context.Context) ([]Role, error) {
	roles, err := db.Table("roles").
		Select("roles.id", "roles.name", "roles.slug", "roles.description", "roles.created_at", "roles.updated_at").
		Join("role_user", "role_user.role_id", "=", "roles.id").
		WhereEq("role_user.user_id", u.ID).
		OrderBy("roles.name").
		Get[Role](ctx)
	if err != nil {
		return nil, err
	}
	u.Roles = roles
	u.IsAdministrator = false
	for _, r := range roles {
		if r.Slug == "administrator" {
			u.IsAdministrator = true
			break
		}
	}
	return roles, nil
}

func (u User) HasRole(ctx context.Context, slug string) (bool, error) {
	count, err := db.Table("roles").
		Join("role_user", "role_user.role_id", "=", "roles.id").
		WhereEq("role_user.user_id", u.ID).
		WhereEq("roles.slug", slug).
		Count(ctx)
	return count > 0, err
}

func (u User) CheckAdmin(ctx context.Context) (bool, error) {
	return u.HasRole(ctx, "administrator")
}

func (u User) AccessibleDataSourceIDs(ctx context.Context) ([]string, error) {
	return db.Table("data_source_user").
		WhereEq("user_id", u.ID).
		Pluck[string](ctx, "data_source_id")
}

func (u User) HasAccessToDataSource(ctx context.Context, dataSourceID string) (bool, error) {
	isAdmin, err := u.CheckAdmin(ctx)
	if err != nil {
		return false, err
	}
	if isAdmin {
		return true, nil
	}
	count, err := db.Table("data_source_user").
		WhereEq("user_id", u.ID).
		WhereEq("data_source_id", dataSourceID).
		Count(ctx)
	return count > 0, err
}
