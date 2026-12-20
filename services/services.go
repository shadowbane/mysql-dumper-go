package services

import (
	"context"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/services/backupconfig"
	"app/services/destinations"
	"app/services/dumper"
)

type Services struct {
	BackupConfig backupconfig.Config
	Destinations *destinations.Registry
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
		DumpFunc:     dumper.Backup,
		TempBaseDir:  filepath.Join(basePath, "storage", "app", "private", "temp"),
		BasePath:     basePath,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
