package models

import (
	"time"

	"go.laravel.com/model"
)

type LoginToken struct {
	model.Model

	ID        string     `json:"id" db:",ulid"`
	UserID    int64      `json:"user_id"`
	Email     string     `json:"email"`
	TokenHash string     `json:"-"`
	Attempts  int        `json:"attempts"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at"`
	CreatedAt time.Time  `json:"created_at"`
}

func (LoginToken) TableName() string { return "login_tokens" }
