package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

type DataSource struct {
	model.Model

	ID            string                   `json:"id" db:",ulid"`
	Name          string                   `json:"name"`
	Host          string                   `json:"host"`
	Port          int                      `json:"port" db:",default"`
	Database      string                   `json:"database"`
	Username      string                   `json:"username"`
	Password      crypt.Encrypted[string]  `json:"-"`
	IsActive      bool                     `json:"is_active" db:",default"`
	SkippedTables *FlexStringList          `json:"skipped_tables"`
	StructureOnly *FlexStringList          `json:"structure_only"`
	CreatedAt     time.Time                `json:"created_at"`
	UpdatedAt     time.Time                `json:"updated_at"`

	LatestBackupLog *BackupLog `json:"latest_backup_log,omitempty" db:"-"`
	IsBackupHealthy bool       `json:"is_backup_healthy" db:"-"`
}

func (DataSource) TableName() string { return "data_sources" }

func (d DataSource) SkippedTablesSlice() []string {
	if d.SkippedTables == nil {
		return nil
	}
	return []string(*d.SkippedTables)
}

func (d DataSource) StructureOnlySlice() []string {
	if d.StructureOnly == nil {
		return nil
	}
	return []string(*d.StructureOnly)
}
