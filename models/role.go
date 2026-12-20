package models

import (
	"time"

	"go.laravel.com/model"
)

type Role struct {
	model.Model

	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description *string   `json:"description"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	UsersCount  int64      `json:"users_count" db:"-"`
	MenuItems   []MenuItem `json:"menu_items,omitempty" db:"-"`
	Permissions []any      `json:"permissions,omitempty" db:"-"`
}

func (Role) TableName() string { return "roles" }
