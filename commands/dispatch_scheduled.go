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
	"app/workflows"
)

type DispatchScheduled struct{}

func (*DispatchScheduled) Name() string { return "backups:dispatch-scheduled" }
func (*DispatchScheduled) Description() string {
	return "Dispatch automated backup workflows for schedules due at the current UTC minute"
}

func (*DispatchScheduled) Run(ctx context.Context, c *console.Console) error {
	now := time.Now().UTC()
	schedules, err := model.Query[models.Schedule]().WhereEq("is_active", true).Get(ctx)
	if err != nil {
		return err
	}

	dispatched := 0
	for i := range schedules {
		sched := &schedules[i]
		if !sched.ShouldRunNow(now) {
			continue
		}

		// Load associated active data sources.
		dsIDs, err := db.Table("data_sources").
			Join("schedule_data_sources", "schedule_data_sources.data_source_id", "=", "data_sources.id").
			WhereEq("schedule_data_sources.schedule_id", sched.ID).
			WhereEq("data_sources.is_active", true).
			Pluck[string](ctx, "data_sources.id")
		if err != nil {
			c.Warn(fmt.Sprintf("schedule %s: failed to load data sources: %v", sched.ID, err))
			continue
		}

		for _, dsID := range dsIDs {
			if dsID == "" {
				continue
			}

			running, err := model.Query[models.BackupLog]().
				WhereEq("data_source_id", dsID).
				WhereIn("status", []any{string(models.StatusPending), string(models.StatusRunning)}).
				Exists(ctx)
			if err != nil || running {
				continue
			}

			schedID := sched.ID
			logRec := models.BackupLog{
				DataSourceID: dsID,
				ScheduleID:   &schedID,
				Status:       models.StatusPending,
				Type:         models.BackupTypeAutomated,
				CreatedAt:    now,
				UpdatedAt:    now,
			}
			if err := model.Create(ctx, &logRec); err != nil {
				c.Warn(fmt.Sprintf("schedule %s: failed to create backup log for %s: %v", sched.ID, dsID, err))
				continue
			}

			initMeta := db.NewJSON(map[string]any{
				"created_at":     now.Format(time.RFC3339),
				"type":           string(logRec.Type),
				"data_source_id": dsID,
				"schedule_id":    schedID,
			})
			_ = model.Create(ctx, &models.BackupLogTimeline{
				BackupLogID: logRec.ID,
				Status:      models.StatusPending,
				Metadata:    &initMeta,
				CreatedAt:   now,
				UpdatedAt:   now,
			})

			if _, err := workflow.StartOnce(ctx, "backup:"+logRec.ID, workflows.RunBackup{BackupLogID: logRec.ID}); err != nil {
				c.Warn(fmt.Sprintf("schedule %s: failed to start workflow for %s: %v", sched.ID, logRec.ID, err))
				continue
			}
			dispatched++
		}

		_, _ = db.Table("schedules").WhereEq("id", sched.ID).Update(ctx, db.Values{
			"last_run_at": now,
			"updated_at":  now,
		})
	}

	c.Line(fmt.Sprintf("Dispatched %d scheduled backup(s).", dispatched))
	return nil
}
