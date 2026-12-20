package cleanup

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services/backupconfig"
	"app/services/destinations"
)

type Result struct {
	DataSourceID    string
	TotalBackups    int
	DeletedBackups  int
	DeletedFiles    int
	NewestPreserved string
}

// Run applies the GFS retention strategy to one data source (or all if empty).
// Never deletes the newest backup or any backup with locked = true.
func Run(ctx context.Context, strategy backupconfig.CleanupStrategy, registry *destinations.Registry, dataSourceID string, now time.Time) ([]Result, error) {
	if dataSourceID != "" {
		res, err := cleanupDataSource(ctx, strategy, registry, dataSourceID, now)
		if err != nil {
			return nil, err
		}
		return []Result{res}, nil
	}

	sources, err := model.Query[models.DataSource]().OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	results := make([]Result, 0, len(sources))
	for _, ds := range sources {
		res, err := cleanupDataSource(ctx, strategy, registry, ds.ID, now)
		if err != nil {
			slog.ErrorContext(ctx, "backup cleanup failed for data source", "data_source_id", ds.ID, "error", err)
			continue
		}
		results = append(results, res)
	}
	return results, nil
}

func cleanupDataSource(ctx context.Context, strategy backupconfig.CleanupStrategy, registry *destinations.Registry, dataSourceID string, now time.Time) (Result, error) {
	backups, err := model.Query[models.BackupLog]().
		WhereEq("data_source_id", dataSourceID).
		WhereIn("status", []any{string(models.StatusCompleted), string(models.StatusPartiallyFailed)}).
		WhereEq("locked", false).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return Result{}, err
	}

	res := Result{
		DataSourceID: dataSourceID,
		TotalBackups: len(backups),
	}
	if len(backups) <= 1 {
		if len(backups) == 1 {
			res.NewestPreserved = backups[0].ID
		}
		return res, nil
	}

	res.NewestPreserved = backups[0].ID
	toDelete := DetermineBackupsToDelete(backups[1:], strategy, now)

	for _, backup := range toDelete {
		files, err := model.Query[models.File]().
			WhereEq("fileable_type", models.BackupLogMorphType).
			WhereEq("fileable_id", backup.ID).
			WhereNull("deleted_at").
			Get(ctx)
		if err != nil {
			return res, err
		}
		if len(files) == 0 {
			continue
		}
		deletedAny := false
		for i := range files {
			f := &files[i]
			dest, err := registry.FromFile(f)
			if err != nil {
				slog.ErrorContext(ctx, "cleanup: destination unavailable for file", "backup_id", backup.ID, "file_id", f.ID, "disk", f.Disk, "error", err)
				continue
			}
			if err := dest.DeleteFile(ctx, f); err != nil {
				slog.ErrorContext(ctx, "cleanup: failed to delete file", "backup_id", backup.ID, "file_id", f.ID, "error", err)
				continue
			}
			res.DeletedFiles++
			deletedAny = true
		}
		if deletedAny {
			res.DeletedBackups++
			nowUTC := now.UTC()
			_, _ = db.Table("backup_logs").WhereEq("id", backup.ID).Update(ctx, db.Values{
				"file_deleted_at": nowUTC,
				"updated_at":      nowUTC,
			})
		}
	}

	return res, nil
}

// DetermineBackupsToDelete expects backups sorted newest-first (excluding the very newest).
func DetermineBackupsToDelete(backups []models.BackupLog, cfg backupconfig.CleanupStrategy, now time.Time) []models.BackupLog {
	keepAllUntil := now.AddDate(0, 0, -cfg.KeepAllDays)
	keepDailyUntil := keepAllUntil.AddDate(0, 0, -cfg.KeepDailyDays)
	keepWeeklyUntil := keepDailyUntil.AddDate(0, 0, -cfg.KeepWeeklyWeeks*7)
	keepMonthlyUntil := keepWeeklyUntil.AddDate(0, -cfg.KeepMonthlyMths, 0)
	keepYearlyUntil := keepMonthlyUntil.AddDate(-cfg.KeepYearlyYears, 0, 0)

	seenDaily := map[string]bool{}
	seenWeekly := map[string]bool{}
	seenMonthly := map[string]bool{}
	seenYearly := map[string]bool{}

	var toDelete []models.BackupLog
	for _, b := range backups {
		ts := b.CreatedAt.UTC()
		switch {
		case ts.After(keepAllUntil):
			continue
		case ts.After(keepDailyUntil):
			key := ts.Format("2006-01-02")
			if seenDaily[key] {
				toDelete = append(toDelete, b)
			} else {
				seenDaily[key] = true
			}
		case ts.After(keepWeeklyUntil):
			year, week := ts.ISOWeek()
			key := fmt.Sprintf("%04d-W%02d", year, week)
			if seenWeekly[key] {
				toDelete = append(toDelete, b)
			} else {
				seenWeekly[key] = true
			}
		case ts.After(keepMonthlyUntil):
			key := ts.Format("2006-01")
			if seenMonthly[key] {
				toDelete = append(toDelete, b)
			} else {
				seenMonthly[key] = true
			}
		case ts.After(keepYearlyUntil):
			key := ts.Format("2006")
			if seenYearly[key] {
				toDelete = append(toDelete, b)
			} else {
				seenYearly[key] = true
			}
		default:
			toDelete = append(toDelete, b)
		}
	}
	return toDelete
}
