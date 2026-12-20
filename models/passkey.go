package models

import (
	"time"

	"go.laravel.com/model"
)

type Passkey struct {
	model.Model

	ID             string     `json:"id" db:",ulid"`
	UserID         int64      `json:"user_id"`
	Name           string     `json:"name"`
	CredentialID   string     `json:"-"`
	Data           string     `json:"-"`
	BackupEligible bool       `json:"backup_eligible" db:",default"`
	BackupState    bool       `json:"synced" db:",default"`
	LastUsedAt     *time.Time `json:"last_used_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (Passkey) TableName() string { return "passkeys" }
