package models

import (
	"math"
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

// DestinationStorageCapacity holds real filesystem capacity metrics for
// Local and SFTP destinations.
type DestinationStorageCapacity struct {
	TotalBytes     int64  `json:"total_bytes"`
	UsedBytes      int64  `json:"used_bytes"`
	AvailableBytes int64  `json:"available_bytes"`
	UsedPercent    int    `json:"used_percent"`
	HumanTotal     string `json:"human_total"`
	HumanUsed      string `json:"human_used"`
	HumanAvailable string `json:"human_available"`
	CheckedAt      string `json:"checked_at"`
}

func NewDestinationStorageCapacity(totalBytes, availableBytes int64) *DestinationStorageCapacity {
	if totalBytes < 0 {
		totalBytes = 0
	}
	if availableBytes < 0 {
		availableBytes = 0
	}
	if availableBytes > totalBytes {
		availableBytes = totalBytes
	}
	usedBytes := totalBytes - availableBytes
	usedPercent := 0
	if totalBytes > 0 {
		usedPercent = int(math.Round((float64(usedBytes) / float64(totalBytes)) * 100))
		if usedPercent < 0 {
			usedPercent = 0
		} else if usedPercent > 100 {
			usedPercent = 100
		}
	}
	return &DestinationStorageCapacity{
		TotalBytes:     totalBytes,
		UsedBytes:      usedBytes,
		AvailableBytes: availableBytes,
		UsedPercent:    usedPercent,
		HumanTotal:     FormatBytes(totalBytes),
		HumanUsed:      FormatBytes(usedBytes),
		HumanAvailable: FormatBytes(availableBytes),
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}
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

	HasSecrets       bool                        `json:"has_secrets" db:"-"`
	StorageBytes     int64                       `json:"storage_bytes" db:"-"`
	HumanStorageSize string                      `json:"human_storage_size" db:"-"`
	FilesCount       int64                       `json:"files_count" db:"-"`
	StorageCapacity  *DestinationStorageCapacity `json:"storage_capacity,omitempty" db:"-"`
}

func (BackupDestination) TableName() string { return "backup_destinations" }

func (d BackupDestination) ConfigValue() DestinationConfigJSON {
	if d.Config == nil {
		return DestinationConfigJSON{}
	}
	return d.Config.V
}
