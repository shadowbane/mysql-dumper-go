package models

import (
	"time"

	"go.laravel.com/model"
)

type MenuItem struct {
	model.Model

	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Grouping   *string    `json:"grouping"`
	Type       *string    `json:"type"`
	Link       *string    `json:"link"`
	ParentID   *int64     `json:"parent_id"`
	Lft        *int       `json:"lft"`
	Rgt        *int       `json:"rgt"`
	Depth      *int       `json:"depth"`
	Icon       *string    `json:"icon"`
	AdminRoute bool       `json:"admin_route" db:",default"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	DeletedAt  *time.Time `json:"deleted_at"`

	Parent   *MenuItem  `json:"parent,omitempty" db:"-"`
	Roles    []Role     `json:"roles,omitempty" db:"-"`
	Children []MenuItem `json:"children,omitempty" db:"-"`
}

func (MenuItem) TableName() string { return "menu_items" }
