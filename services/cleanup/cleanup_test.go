package cleanup_test

import (
	"testing"
	"time"

	"app/models"
	"app/services/backupconfig"
	"app/services/cleanup"
)

func TestDetermineBackupsToDeleteGFS(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	strategy := backupconfig.CleanupStrategy{
		KeepAllDays:     7,
		KeepDailyDays:   16,
		KeepWeeklyWeeks: 8,
		KeepMonthlyMths: 4,
		KeepYearlyYears: 2,
	}

	mk := func(id string, ts time.Time) models.BackupLog {
		return models.BackupLog{ID: id, CreatedAt: ts}
	}

	// Sorted newest-first (caller already stripped the absolute newest backup).
	backups := []models.BackupLog{
		// Keep-all window (<7 days old): keep both from same day.
		mk("keepall-1", now.AddDate(0, 0, -2)),
		mk("keepall-2", now.AddDate(0, 0, -2).Add(-2*time.Hour)),
		// Daily window (7..23 days old): keep newest per day, delete older same-day.
		mk("daily-keep", now.AddDate(0, 0, -10)),
		mk("daily-drop", now.AddDate(0, 0, -10).Add(-3*time.Hour)),
		// Beyond yearly retention (> ~2.5 years old): always delete.
		mk("ancient-drop", now.AddDate(-4, 0, 0)),
	}

	del := cleanup.DetermineBackupsToDelete(backups, strategy, now)
	got := map[string]bool{}
	for _, b := range del {
		got[b.ID] = true
	}

	if got["keepall-1"] || got["keepall-2"] {
		t.Fatalf("expected keep-all window backups to be preserved, got deleted: %v", got)
	}
	if got["daily-keep"] {
		t.Fatalf("expected newest daily backup to be preserved, got deleted: %v", got)
	}
	if !got["daily-drop"] {
		t.Fatalf("expected older same-day backup to be deleted, got: %v", got)
	}
	if !got["ancient-drop"] {
		t.Fatalf("expected backup past yearly retention to be deleted, got: %v", got)
	}
}
