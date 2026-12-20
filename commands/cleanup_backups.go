package commands

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/console"

	"app/services"
	"app/services/cleanup"
)

type CleanupBackups struct {
	DataSource string `flag:"data-source" desc:"Limit cleanup to a specific data source ULID"`
}

func (*CleanupBackups) Name() string { return "backups:cleanup" }
func (*CleanupBackups) Description() string {
	return "Delete expired backup files according to the GFS retention strategy (preserving newest and locked backups)"
}

func (cmd *CleanupBackups) Run(ctx context.Context, c *console.Console) error {
	svc := services.From(ctx)
	bcfg := svc.ResolveConfig(ctx)
	results, err := cleanup.Run(ctx, bcfg.CleanupStrategy, svc.ResolveDestinations(ctx), cmd.DataSource, time.Now().UTC())
	if err != nil {
		return err
	}
	totalDeleted := 0
	for _, r := range results {
		totalDeleted += r.DeletedFiles
		c.Line(fmt.Sprintf("DataSource %s: deleted %d file(s) across %d backup(s) (newest preserved: %s)",
			r.DataSourceID, r.DeletedFiles, r.DeletedBackups, r.NewestPreserved))
	}
	c.Line(fmt.Sprintf("Cleanup finished. Total deleted files: %d", totalDeleted))
	return nil
}
