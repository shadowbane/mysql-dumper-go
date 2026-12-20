package models

import (
	"time"

	"go.laravel.com/model"
)

type File struct {
	model.Model

	ID           string     `json:"id" db:",ulid"`
	Filename     string     `json:"filename"`
	Path         string     `json:"path"`
	Disk         string     `json:"disk"`
	Label        *string    `json:"label"`
	MimeType     *string    `json:"mime_type"`
	SizeBytes    int64      `json:"size_bytes"`
	FileableType *string    `json:"fileable_type"`
	FileableID   *string    `json:"fileable_id"`
	IsPublic     bool       `json:"is_public" db:",default"`
	Hash         *string    `json:"hash"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	DeletedAt    *time.Time `json:"deleted_at"`

	HumanSize   string `json:"human_size" db:"-"`
	CanDownload bool   `json:"can_download" db:"-"`
}

func (File) TableName() string { return "files" }

func (f *File) PopulateComputed() {
	f.HumanSize = FormatBytes(f.SizeBytes)
}
