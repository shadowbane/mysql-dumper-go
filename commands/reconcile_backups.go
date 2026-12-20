package commands

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"

	"app/models"
	"app/services"
)

type ReconcileBackups struct {
	DryRun bool `flag:"dry-run" desc:"Report actions without changing any records"`
}

func (*ReconcileBackups) Name() string { return "backups:reconcile" }
func (*ReconcileBackups) Description() string {
	return "Recover stranded backup workflows and mark backups stuck in Running beyond BACKUP_STUCK_AFTER_MINUTES as Failed"
}

func (cmd *ReconcileBackups) Run(ctx context.Context, c *console.Console) error {
	svc := services.From(ctx)
	threshold := time.Now().UTC().Add(-svc.ResolveConfig(ctx).Delivery.StuckAfter)

	if !cmd.DryRun {
		recovered, err := workflow.From(ctx).Recover(ctx)
		if err != nil {
			c.Warn(fmt.Sprintf("workflow recover error: %v", err))
		} else {
			c.Line(fmt.Sprintf("Recovered %d stranded workflow run(s).", recovered))
		}
	} else {
		c.Line("[dry-run] Would run workflow.Recover()")
	}

	stuck, err := model.Query[models.BackupLog]().
		WhereEq("status", string(models.StatusRunning)).
		Where("updated_at", "<", threshold).
		Get(ctx)
	if err != nil {
		return err
	}

	for i := range stuck {
		logRec := &stuck[i]
		if cmd.DryRun {
			c.Line(fmt.Sprintf("[dry-run] Would mark stuck running backup %s as Failed", logRec.ID))
			continue
		}

		now := time.Now().UTC()
		reason := "Backup stuck in running state beyond the stuck_after_minutes threshold — the dump worker likely died"
		errs := []map[string]any{}
		if logRec.Errors != nil && logRec.Errors.V != nil {
			errs = append(errs, logRec.Errors.V...)
		}
		errs = append(errs, map[string]any{
			"message":   reason,
			"timestamp": now.Format(time.RFC3339),
		})
		eJSON := db.NewJSON(errs)
		logRec.Status = models.StatusFailed
		logRec.Errors = &eJSON
		logRec.CompletedAt = &now
		logRec.UpdatedAt = now
		if err := model.Save(ctx, logRec); err != nil {
			c.Warn(fmt.Sprintf("failed to mark backup %s as failed: %v", logRec.ID, err))
			continue
		}

		tMeta := db.NewJSON(map[string]any{
			"failed_at":     now.Format(time.RFC3339),
			"error_message": reason,
			"reconciled":    true,
		})
		_ = model.Create(ctx, &models.BackupLogTimeline{
			BackupLogID: logRec.ID,
			Status:      models.StatusFailed,
			Metadata:    &tMeta,
			CreatedAt:   now,
			UpdatedAt:   now,
		})
		c.Line(fmt.Sprintf("Marked stuck running backup %s as Failed.", logRec.ID))
	}

	return nil
}
