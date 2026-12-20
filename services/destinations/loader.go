package destinations

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/model"

	"app/models"
	"app/services/backupconfig"
	"app/services/secrets"
)

// BuildFromModel constructs a Destination from a persisted BackupDestination
// row, decrypting credentials with the post-quantum ML-KEM-1024 vault.
func BuildFromModel(rec models.BackupDestination, vault *secrets.Vault, baseDir string) (Destination, error) {
	disk := strings.TrimSpace(rec.Disk)
	if disk == "" {
		return nil, fmt.Errorf("destination %q has an empty disk identifier", rec.Name)
	}

	var sec models.DestinationSecrets
	if rec.EncryptedSecrets != nil && strings.TrimSpace(*rec.EncryptedSecrets) != "" {
		if vault == nil {
			return nil, fmt.Errorf("destination %q has encrypted secrets but secrets vault is unavailable", rec.Name)
		}
		if err := vault.DecryptJSON(*rec.EncryptedSecrets, &sec); err != nil {
			return nil, fmt.Errorf("decrypt secrets for destination %q: %w", rec.Name, err)
		}
	}

	return BuildFromParts(rec.Driver, disk, rec.Path, rec.ConfigValue(), sec, baseDir)
}

// BuildFromParts constructs a Destination from explicit config + decrypted
// secret structs. Useful both for DB rows and live connection testing before saving.
func BuildFromParts(driver, disk, basePath string, cfg models.DestinationConfigJSON, sec models.DestinationSecrets, baseDir string) (Destination, error) {
	disk = strings.TrimSpace(disk)
	if disk == "" {
		return nil, fmt.Errorf("destination disk cannot be empty")
	}

	switch strings.ToLower(strings.TrimSpace(driver)) {
	case models.DestinationDriverLocal:
		root := strings.TrimSpace(cfg.Root)
		if root == "" {
			root = "storage/app/private"
		}
		return NewLocalWithRoot(disk, basePath, root, baseDir), nil

	case models.DestinationDriverS3:
		region := strings.TrimSpace(cfg.Region)
		if region == "" {
			region = "us-east-1"
		}
		return NewS3WithConfig(disk, basePath, config.S3Disk{
			Bucket:    strings.TrimSpace(cfg.Bucket),
			Region:    region,
			Endpoint:  strings.TrimSpace(cfg.Endpoint),
			PathStyle: cfg.UsePathStyleEndpoint,
			URL:       strings.TrimSpace(cfg.URL),
			Credentials: config.AWSCredentials{
				AccessKeyID:     strings.TrimSpace(sec.AccessKeyID),
				SecretAccessKey: strings.TrimSpace(sec.SecretAccessKey),
				SessionToken:    strings.TrimSpace(sec.SessionToken),
			},
		}, baseDir), nil

	case models.DestinationDriverSFTP:
		port := cfg.Port
		if port <= 0 {
			port = 22
		}
		root := strings.TrimSpace(cfg.Root)
		if root == "" {
			root = "/backups"
		}
		return NewSftp(disk, basePath, backupconfig.SFTPConfig{
			Host:          strings.TrimSpace(cfg.Host),
			Port:          port,
			Username:      strings.TrimSpace(cfg.Username),
			PrivateKeyPEM: sec.PrivateKey,
			Passphrase:    sec.Passphrase,
			KeyOnly:       true, // DB-managed SFTP strictly requires SSH private keys (no password auth)
			Root:          root,
			Timeout:       30 * time.Second,
		}), nil

	default:
		return nil, fmt.Errorf("unsupported destination driver %q", driver)
	}
}

// LoadRegistry builds a destination registry from the backup_destinations table.
// When no rows exist in the database (fresh install or workflow unit tests), it
// returns fallback unchanged. Disabled DB destinations and fallback .env disks
// are registered as inactive lookup entries so existing backup files can still
// be downloaded and deleted.
func LoadRegistry(ctx context.Context, fallback *Registry, vault *secrets.Vault, baseDir string) (*Registry, error) {
	rows, err := model.Query[models.BackupDestination]().OrderBy("name").Get(ctx)
	if err != nil {
		return fallback, err
	}
	if len(rows) == 0 {
		return fallback, nil
	}

	reg := &Registry{
		byID:  map[string]Destination{},
		byDsk: map[string]Destination{},
	}
	for _, row := range rows {
		d, err := BuildFromModel(row, vault, baseDir)
		if err != nil {
			continue
		}
		if row.IsActive {
			reg.Register(d)
		} else {
			reg.RegisterInactive(d)
		}
	}
	reg.MergeFallbackInactive(fallback)
	return reg, nil
}
