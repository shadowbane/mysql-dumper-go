package services

import (
	"context"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/services/backupconfig"
	"app/services/destinations"
	"app/services/dumper"
	"app/services/mailer"
	"app/services/secrets"
	"app/services/settings"
	"app/services/turnstile"
	"app/services/updater"
	"app/version"
)

type Services struct {
	BackupConfig        backupconfig.Config
	Destinations        *destinations.Registry
	Vault               *secrets.Vault
	Updater             *updater.Updater
	DumpFunc            func(ctx context.Context, spec dumper.ConnectionSpec, opts dumper.DumpOptions) (*dumper.BackupResult, error)
	SendMailFunc        func(ctx context.Context, cfg backupconfig.MailConfig, msg mailer.Message) error
	TurnstileVerifyFunc func(ctx context.Context, cfg backupconfig.TurnstileConfig, token, remoteIP string) error
	TempBaseDir         string
	BasePath            string
}

func New(env *config.Env, app *laravel.App) Services {
	basePath := app.Config().App.BasePath
	if basePath == "" {
		basePath = "."
	}
	bcfg := backupconfig.Load(env, basePath)
	return Services{
		BackupConfig:        bcfg,
		Destinations:        destinations.NewRegistry(bcfg),
		Vault:               secrets.NewVault(basePath, bcfg.SecretsKeyPath),
		Updater:             updater.New(bcfg.Update, basePath, version.Version),
		DumpFunc:            dumper.Backup,
		SendMailFunc:        mailer.Send,
		TurnstileVerifyFunc: turnstile.Verify,
		TempBaseDir:         filepath.Join(basePath, "storage", "app", "private", "temp"),
		BasePath:            basePath,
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
