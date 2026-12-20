package workflows

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"

	"app/models"
	"app/services"
	"app/services/dumper"
	"app/services/queuestatus"
)

var All = []any{
	RunBackup{},
}

// RunBackup orchestrates the full backup lifecycle durably across worker restarts:
//  1. dump: dumps the MySQL database to a temporary .zip (tries=1, timeout=1h).
//  2. prepare-destinations: records every configured destination + timeline row.
//  3. store:<destID>: uploads concurrently per destination with exponential backoff.
//  4. finalize: deterministically sets Completed / Partially Failed / Failed and cleans temp files.
type RunBackup struct {
	BackupLogID string `json:"backup_log_id"`
}

func (RunBackup) WorkflowOptions() workflow.Options {
	return workflow.Options{
		Queue: queuestatus.QueueBackups,
	}
}

type DumpOutput struct {
	Skipped            bool             `json:"skipped"`
	TempDir            string           `json:"temp_dir"`
	FullPath           string           `json:"full_path"`
	Filename           string           `json:"filename"`
	FileSize           int64            `json:"file_size"`
	TablesBackedUp     int              `json:"tables_backed_up"`
	ViewsBackedUp      int              `json:"views_backed_up"`
	SkippedTables      []string         `json:"skipped_tables"`
	StructureOnlyTable []string         `json:"structure_only_tables"`
	Warnings           []dumper.Warning `json:"warnings,omitempty"`
}

type DestinationPlan struct {
	DestinationID string `json:"destination_id"`
	TimelineID    int64  `json:"timeline_id"`
}

type DestinationOutcome struct {
	DestinationID string `json:"destination_id"`
	Success       bool   `json:"success"`
	FilePath      string `json:"file_path,omitempty"`
	Error         string `json:"error,omitempty"`
}

func (b RunBackup) Handle(run *workflow.Run) error {
	runID := string(run.ID())

	// Stage 1: Dump DB -> temp .zip (runs at most once).
	dumpOut, err := run.Step("dump", b.dumpDatabase(runID),
		workflow.Tries(1),
		workflow.Timeout(time.Hour),
	)
	if err != nil {
		_ = run.Do("mark-dump-failed", b.markFailed(err.Error()))
		return err
	}
	if dumpOut.Skipped {
		return nil
	}

	// Stage 2: Resolve all configured destinations and seed timeline rows once.
	plans, err := run.Step("prepare-destinations", b.prepareDestinations(dumpOut),
		workflow.Tries(1),
	)
	if err != nil {
		_ = run.Do("cleanup-no-destinations", b.cleanupTemp(dumpOut.TempDir, dumpOut.FullPath))
		_ = run.Do("mark-prepare-failed", b.markFailed(err.Error()))
		return err
	}

	// Stage 3: Fan out to every destination concurrently.
	// Launch all tasks before waiting so a backoff suspension lets siblings finish first.
	delivery, err := run.Step("delivery-policy", b.loadDeliveryPolicy, workflow.Tries(1))
	if err != nil {
		return err
	}

	tasks := make(map[string]*workflow.Task[DestinationOutcome], len(plans))
	for _, plan := range plans {
		opts := []workflow.StepOption{
			workflow.Tries(delivery.MaxAttempts),
			workflow.Timeout(time.Hour),
		}
		if len(delivery.BackoffSeconds) > 0 {
			backoffs := make([]time.Duration, len(delivery.BackoffSeconds))
			for i, s := range delivery.BackoffSeconds {
				backoffs[i] = time.Duration(s) * time.Second
			}
			opts = append(opts, workflow.Backoff(backoffs...))
		}
		tasks[plan.DestinationID] = run.Go(
			"store:"+plan.DestinationID,
			b.storeToDestination(plan, dumpOut, delivery),
			opts...,
		)
	}

	// Fan-in: wait for EVERY destination — never short-circuit on first failure.
	outcomes := make([]DestinationOutcome, 0, len(plans))
	for _, plan := range plans {
		res, stepErr := tasks[plan.DestinationID].Wait()
		if stepErr != nil {
			outcomes = append(outcomes, DestinationOutcome{
				DestinationID: plan.DestinationID,
				Success:       false,
				Error:         stepErr.Error(),
			})
			continue
		}
		outcomes = append(outcomes, res)
	}

	// Stage 4: Deterministic finalize (Completed / Partially Failed / Failed) + cleanup.
	return run.Do("finalize", b.finalizeAndCleanup(dumpOut, outcomes),
		workflow.Tries(3),
	)
}

type deliveryPolicy struct {
	MaxAttempts    int   `json:"max_attempts"`
	BackoffSeconds []int `json:"backoff_seconds"`
}

func (b RunBackup) loadDeliveryPolicy(ctx context.Context) (deliveryPolicy, error) {
	dc := services.From(ctx).ResolveConfig(ctx).Delivery
	maxAttempts := dc.MaxAttempts
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	durs := dc.BackoffDurations()
	secs := make([]int, len(durs))
	for i, d := range durs {
		secs[i] = int(d.Seconds())
	}
	return deliveryPolicy{
		MaxAttempts:    maxAttempts,
		BackoffSeconds: secs,
	}, nil
}

func (b RunBackup) dumpDatabase(runID string) func(ctx context.Context) (DumpOutput, error) {
	return func(ctx context.Context) (DumpOutput, error) {
		logRec, err := model.Find[models.BackupLog](ctx, b.BackupLogID)
		if err != nil {
			return DumpOutput{}, workflow.Fatal(fmt.Errorf("backup log %s not found: %w", b.BackupLogID, err))
		}
		if logRec.IsTerminal() || logRec.Status == models.StatusBackupReady || logRec.Status == models.StatusStoringToDestinations {
			return DumpOutput{Skipped: true}, nil
		}

		ds, err := model.Find[models.DataSource](ctx, logRec.DataSourceID)
		if err != nil {
			return DumpOutput{}, workflow.Fatal(fmt.Errorf("data source %s not found: %w", logRec.DataSourceID, err))
		}

		now := time.Now().UTC()
		meta := map[string]any{}
		if logRec.Metadata != nil && logRec.Metadata.V != nil {
			for k, v := range logRec.Metadata.V {
				meta[k] = v
			}
		}
		meta["workflow_run_id"] = runID

		logRec.Status = models.StatusRunning
		logRec.StartedAt = &now
		logRec.Metadata = ptrJSON(meta)
		logRec.UpdatedAt = now
		if err := model.Save(ctx, &logRec); err != nil {
			return DumpOutput{}, err
		}
		if err := recordTimeline(ctx, logRec.ID, models.StatusRunning, map[string]any{
			"started_at":      now.Format(time.RFC3339),
			"workflow_run_id": runID,
		}); err != nil {
			return DumpOutput{}, err
		}

		svc := services.From(ctx)
		bcfg := svc.ResolveConfig(ctx)
		dumpFn := svc.DumpFunc
		if dumpFn == nil {
			dumpFn = dumper.Backup
		}
		res, err := dumpFn(ctx, dumper.ConnectionSpec{
			Host:          ds.Host,
			Port:          ds.Port,
			Database:      ds.Database,
			Username:      ds.Username,
			Password:      ds.Password.Value,
			SkippedTables: ds.SkippedTablesSlice(),
			StructureOnly: ds.StructureOnlySlice(),
		}, dumper.DumpOptions{
			CompressionMethod: bcfg.Compression.Method,
			CompressionLevel:  bcfg.Compression.Level,
			TempBaseDir:       svc.TempBaseDir,
			BackupLogID:       logRec.ID,
			DataSourceID:      ds.ID,
		})
		if err != nil {
			return DumpOutput{}, workflow.Fatal(err)
		}

		readyAt := time.Now().UTC()
		meta["database"] = ds.Database
		meta["tables_backed_up"] = res.TablesBackedUp
		meta["views_backed_up"] = res.ViewsBackedUp
		meta["structure_only_tables"] = res.StructureOnlyTable
		meta["skipped_tables"] = res.SkippedTables

		logRec.Status = models.StatusBackupReady
		logRec.Filename = &res.Filename
		logRec.FileSize = &res.FileSize
		logRec.Metadata = ptrJSON(meta)
		if len(res.Warnings) > 0 {
			existing := sliceWarnings(logRec.Warnings)
			for _, w := range res.Warnings {
				existing = append(existing, map[string]any{
					"message": w.Message,
					"object":  w.Object,
					"error":   w.Error,
				})
			}
			wJSON := db.NewJSON(existing)
			logRec.Warnings = &wJSON
		}
		logRec.UpdatedAt = readyAt
		if err := model.Save(ctx, &logRec); err != nil {
			return DumpOutput{}, err
		}
		if err := recordTimeline(ctx, logRec.ID, models.StatusBackupReady, map[string]any{
			"backup_ready_at": readyAt.Format(time.RFC3339),
			"backup_metadata": meta,
		}); err != nil {
			return DumpOutput{}, err
		}

		return DumpOutput{
			TempDir:            res.TempDir,
			FullPath:           res.FullPath,
			Filename:           res.Filename,
			FileSize:           res.FileSize,
			TablesBackedUp:     res.TablesBackedUp,
			ViewsBackedUp:      res.ViewsBackedUp,
			SkippedTables:      res.SkippedTables,
			StructureOnlyTable: res.StructureOnlyTable,
			Warnings:           res.Warnings,
		}, nil
	}
}

func (b RunBackup) prepareDestinations(dumpOut DumpOutput) func(ctx context.Context) ([]DestinationPlan, error) {
	return func(ctx context.Context) ([]DestinationPlan, error) {
		dests := services.From(ctx).ResolveDestinations(ctx).All()
		if len(dests) == 0 {
			return nil, workflow.Fatal(errors.New("no backup destinations configured"))
		}

		destIDs := make([]string, 0, len(dests))
		for _, d := range dests {
			destIDs = append(destIDs, d.ID())
		}

		now := time.Now().UTC()
		if err := recordTimeline(ctx, b.BackupLogID, models.StatusBackupReady, map[string]any{
			"storing_phase_started": now.Format(time.RFC3339),
			"total_destinations":    len(dests),
			"destinations_list":     destIDs,
			"temp_file_path":        dumpOut.FullPath,
		}); err != nil {
			return nil, err
		}

		plans := make([]DestinationPlan, 0, len(dests))
		for _, d := range dests {
			tl := models.BackupLogTimeline{
				BackupLogID: b.BackupLogID,
				Status:      models.StatusStoringToDestinations,
				Metadata: ptrJSON(map[string]any{
					"destination_id": d.ID(),
					"has_started":    false,
					"queued_at":      now.Format(time.RFC3339),
					"retries":        0,
				}),
				CreatedAt: now,
				UpdatedAt: now,
			}
			if err := model.Create(ctx, &tl); err != nil {
				return nil, err
			}
			plans = append(plans, DestinationPlan{
				DestinationID: d.ID(),
				TimelineID:    tl.ID,
			})
		}

		return plans, nil
	}
}

func (b RunBackup) storeToDestination(plan DestinationPlan, dumpOut DumpOutput, policy deliveryPolicy) func(ctx context.Context) (DestinationOutcome, error) {
	return func(ctx context.Context) (DestinationOutcome, error) {
		attempt := workflow.CurrentStep(ctx).Number
		retries := attempt - 1
		startedAt := time.Now().UTC()

		_ = mergeTimelineMetadata(ctx, plan.TimelineID, map[string]any{
			"has_started":     true,
			"started_at":      startedAt.Format(time.RFC3339),
			"retries":         retries,
			"retry_scheduled": false,
		})

		dest, ok := services.From(ctx).ResolveDestinations(ctx).Get(plan.DestinationID)
		if !ok {
			err := fmt.Errorf("destination %s is not configured", plan.DestinationID)
			_ = mergeTimelineMetadata(ctx, plan.TimelineID, map[string]any{
				"success":         false,
				"error_message":   err.Error(),
				"failed_at":       time.Now().UTC().Format(time.RFC3339),
				"retries":         retries,
				"will_retry":      false,
				"retry_scheduled": false,
			})
			return DestinationOutcome{}, workflow.Fatal(err)
		}

		if _, err := os.Stat(dumpOut.FullPath); err != nil {
			err = fmt.Errorf("temporary backup file no longer exists: %s", dumpOut.FullPath)
			_ = mergeTimelineMetadata(ctx, plan.TimelineID, map[string]any{
				"success":         false,
				"error_message":   err.Error(),
				"failed_at":       time.Now().UTC().Format(time.RFC3339),
				"retries":         retries,
				"will_retry":      false,
				"retry_scheduled": false,
			})
			return DestinationOutcome{}, workflow.Fatal(err)
		}

		storedPath, err := dest.Store(ctx, b.BackupLogID, dumpOut.FullPath, dumpOut.Filename)
		if err != nil {
			willRetry := attempt < policy.MaxAttempts
			patch := map[string]any{
				"success":         false,
				"error_message":   err.Error(),
				"failed_at":       time.Now().UTC().Format(time.RFC3339),
				"retries":         retries,
				"will_retry":      willRetry,
				"retry_scheduled": willRetry,
			}
			if willRetry && len(policy.BackoffSeconds) > 0 {
				idx := retries
				if idx >= len(policy.BackoffSeconds) {
					idx = len(policy.BackoffSeconds) - 1
				}
				patch["delay_seconds"] = policy.BackoffSeconds[idx]
				patch["retry_scheduled_at"] = time.Now().UTC().Format(time.RFC3339)
			}
			_ = mergeTimelineMetadata(ctx, plan.TimelineID, patch)
			return DestinationOutcome{}, err
		}

		completedAt := time.Now().UTC()
		_ = mergeTimelineMetadata(ctx, plan.TimelineID, map[string]any{
			"success":         true,
			"file_path":       storedPath,
			"completed_at":    completedAt.Format(time.RFC3339),
			"retries":         retries,
			"will_retry":      false,
			"retry_scheduled": false,
		})

		return DestinationOutcome{
			DestinationID: plan.DestinationID,
			Success:       true,
			FilePath:      storedPath,
		}, nil
	}
}

func (b RunBackup) finalizeAndCleanup(dumpOut DumpOutput, outcomes []DestinationOutcome) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		defer func() {
			cleanupFiles(dumpOut.TempDir, dumpOut.FullPath)
		}()

		logRec, err := model.Find[models.BackupLog](ctx, b.BackupLogID)
		if err != nil {
			return err
		}

		successes := 0
		failures := 0
		var succeededIDs []string
		var failedList []map[string]any

		for _, o := range outcomes {
			if o.Success {
				successes++
				succeededIDs = append(succeededIDs, o.DestinationID)
			} else {
				failures++
				failedList = append(failedList, map[string]any{
					"destination_id": o.DestinationID,
					"error":          o.Error,
				})
			}
		}

		meta := map[string]any{}
		if logRec.Metadata != nil && logRec.Metadata.V != nil {
			for k, v := range logRec.Metadata.V {
				meta[k] = v
			}
		}
		meta["destinations_succeeded"] = successes
		meta["destinations_failed"] = failures
		meta["total_destinations"] = len(outcomes)
		meta["successful_destinations"] = succeededIDs
		meta["failed_destinations"] = failedList

		now := time.Now().UTC()
		logRec.Metadata = ptrJSON(meta)
		logRec.CompletedAt = &now
		logRec.UpdatedAt = now

		switch {
		case successes > 0 && failures == 0:
			logRec.Status = models.StatusCompleted
			if err := model.Save(ctx, &logRec); err != nil {
				return err
			}
			return recordTimeline(ctx, logRec.ID, models.StatusCompleted, map[string]any{
				"completed_at":    now.Format(time.RFC3339),
				"backup_metadata": meta,
			})

		case successes > 0:
			logRec.Status = models.StatusPartiallyFailed
			warnings := sliceWarnings(logRec.Warnings)
			warnings = append(warnings, map[string]any{
				"message":                fmt.Sprintf("Some destinations failed: %d out of %d", failures, len(outcomes)),
				"destinations_succeeded": successes,
				"destinations_failed":    failures,
				"failed_destinations":    failedList,
			})
			wJSON := db.NewJSON(warnings)
			logRec.Warnings = &wJSON
			if err := model.Save(ctx, &logRec); err != nil {
				return err
			}
			return recordTimeline(ctx, logRec.ID, models.StatusPartiallyFailed, map[string]any{
				"partially_failed_at": now.Format(time.RFC3339),
				"backup_metadata":     meta,
			})

		default:
			logRec.Status = models.StatusFailed
			errs := sliceWarnings(logRec.Errors)
			errs = append(errs, map[string]any{
				"message":             fmt.Sprintf("All backup destinations failed: %d out of %d", failures, len(outcomes)),
				"failed_destinations": failedList,
				"timestamp":           now.Format(time.RFC3339),
			})
			eJSON := db.NewJSON(errs)
			logRec.Errors = &eJSON
			if err := model.Save(ctx, &logRec); err != nil {
				return err
			}
			return recordTimeline(ctx, logRec.ID, models.StatusFailed, map[string]any{
				"failed_at":           now.Format(time.RFC3339),
				"error_message":       fmt.Sprintf("All backup destinations failed: %d out of %d", failures, len(outcomes)),
				"failed_destinations": failedList,
			})
		}
	}
}

func (b RunBackup) markFailed(reason string) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		logRec, err := model.Find[models.BackupLog](ctx, b.BackupLogID)
		if err != nil {
			return err
		}
		if logRec.Status == models.StatusFailed {
			return nil
		}
		now := time.Now().UTC()
		errs := sliceWarnings(logRec.Errors)
		errs = append(errs, map[string]any{
			"message":   reason,
			"timestamp": now.Format(time.RFC3339),
		})
		eJSON := db.NewJSON(errs)
		logRec.Status = models.StatusFailed
		logRec.Errors = &eJSON
		logRec.CompletedAt = &now
		logRec.UpdatedAt = now
		if err := model.Save(ctx, &logRec); err != nil {
			return err
		}
		return recordTimeline(ctx, logRec.ID, models.StatusFailed, map[string]any{
			"failed_at":     now.Format(time.RFC3339),
			"error_message": reason,
		})
	}
}

func (b RunBackup) cleanupTemp(tempDir, zipPath string) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		cleanupFiles(tempDir, zipPath)
		return nil
	}
}

func cleanupFiles(tempDir, zipPath string) {
	if zipPath != "" {
		_ = os.Remove(zipPath)
	}
	if tempDir != "" {
		entries, err := os.ReadDir(tempDir)
		if err == nil && len(entries) == 0 {
			_ = os.Remove(tempDir)
		}
		parent := filepath.Dir(tempDir)
		if parentEntries, err := os.ReadDir(parent); err == nil && len(parentEntries) == 0 {
			_ = os.Remove(parent)
		}
	}
}

func recordTimeline(ctx context.Context, backupLogID string, status models.BackupStatus, meta map[string]any) error {
	now := time.Now().UTC()
	tl := models.BackupLogTimeline{
		BackupLogID: backupLogID,
		Status:      status,
		Metadata:    ptrJSON(meta),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	return model.Create(ctx, &tl)
}

func mergeTimelineMetadata(ctx context.Context, timelineID int64, patch map[string]any) error {
	tl, err := model.Find[models.BackupLogTimeline](ctx, timelineID)
	if err != nil {
		return err
	}
	meta := map[string]any{}
	if tl.Metadata != nil && tl.Metadata.V != nil {
		for k, v := range tl.Metadata.V {
			meta[k] = v
		}
	}
	for k, v := range patch {
		meta[k] = v
	}
	now := time.Now().UTC()
	tl.Metadata = ptrJSON(meta)
	tl.UpdatedAt = now
	return model.Save(ctx, &tl)
}

func ptrJSON(m map[string]any) *db.JSON[map[string]any] {
	j := db.NewJSON(m)
	return &j
}

func sliceWarnings(j *db.JSON[[]map[string]any]) []map[string]any {
	if j == nil || j.V == nil {
		return []map[string]any{}
	}
	return append([]map[string]any{}, j.V...)
}
