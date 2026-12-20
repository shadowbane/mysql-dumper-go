package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	DestinationDriverLocal = "local"
	DestinationDriverS3    = "s3"
	DestinationDriverSFTP  = "sftp"
)

// DestinationConfigJSON holds non-secret configuration per destination driver.
type DestinationConfigJSON struct {
	// Local
	Root string `json:"root,omitempty"`

	// S3
	Bucket               string `json:"bucket,omitempty"`
	Region               string `json:"region,omitempty"`
	Endpoint             string `json:"endpoint,omitempty"`
	URL                  string `json:"url,omitempty"`
	UsePathStyleEndpoint bool   `json:"use_path_style_endpoint,omitempty"`

	// SFTP (SSH key authentication only — no password)
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Username string `json:"username,omitempty"`
}

// DestinationSecrets holds sensitive credentials encrypted at rest via ML-KEM-1024.
type DestinationSecrets struct {
	// S3
	AccessKeyID     string `json:"access_key_id,omitempty"`
	SecretAccessKey string `json:"secret_access_key,omitempty"`
	SessionToken    string `json:"session_token,omitempty"`

	// SFTP (SSH private key PEM + optional passphrase; password auth is intentionally disallowed)
	PrivateKey string `json:"private_key,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

type BackupDestination struct {
	model.Model

	ID               string                          `json:"id" db:",ulid"`
	Name             string                          `json:"name"`
	Driver           string                          `json:"driver"`
	Disk             string                          `json:"disk"`
	Path             string                          `json:"path"`
	IsActive         bool                            `json:"is_active" db:",default"`
	Config           *db.JSON[DestinationConfigJSON] `json:"config"`
	EncryptedSecrets *string                         `json:"-"`
	CreatedAt        time.Time                       `json:"created_at"`
	UpdatedAt        time.Time                       `json:"updated_at"`

	HasSecrets bool `json:"has_secrets" db:"-"`
}

func (BackupDestination) TableName() string { return "backup_destinations" }

func (d BackupDestination) ConfigValue() DestinationConfigJSON {
	if d.Config == nil {
		return DestinationConfigJSON{}
	}
	return d.Config.V
}
