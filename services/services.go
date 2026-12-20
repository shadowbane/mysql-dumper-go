package services

import (
	"context"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/services/backupconfig"
	"app/services/destinations"
	"app/services/dumper"
	"app/services/secrets"
	"app/services/settings"
)

type Services struct {
	BackupConfig backupconfig.Config
	Destinations *destinations.Registry
	Vault        *secrets.Vault
	DumpFunc     func(ctx context.Context, spec dumper.ConnectionSpec, opts dumper.DumpOptions) (*dumper.BackupResult, error)
	TempBaseDir  string
	BasePath     string
}

func New(env *config.Env, app *laravel.App) Services {
	basePath := app.Config().App.BasePath
	if basePath == "" {
		basePath = "."
	}
	bcfg := backupconfig.Load(env, basePath)
	return Services{
		BackupConfig: bcfg,
		Destinations: destinations.NewRegistry(bcfg),
		Vault:        secrets.NewVault(basePath, bcfg.SecretsKeyPath),
		DumpFunc:     dumper.Backup,
		TempBaseDir:  filepath.Join(basePath, "storage", "app", "private", "temp"),
		BasePath:     basePath,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// ResolveConfig returns the effective backup & UI configuration by overlaying
// cached database settings on top of the .env baseline.
func (s *Services) ResolveConfig(ctx context.Context) backupconfig.Config {
	return settings.ResolveConfig(ctx, s.BackupConfig, s.Vault)
}

// ResolveDestinations returns the effective backup destinations registry,
// loading from the backup_destinations table (with ML-KEM-1024 secret decryption)
// when rows exist, or falling back to s.Destinations (.env / test mocks).
func (s *Services) ResolveDestinations(ctx context.Context) *destinations.Registry {
	reg, err := destinations.LoadRegistry(ctx, s.Destinations, s.Vault, s.BasePath)
	if err != nil || reg == nil {
		return s.Destinations
	}
	return reg
}
