package feature_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"go.laravel.com/workflow"
	"go.laravel.com/workflowtest"

	"app/models"
	"app/services"
	"app/services/destinations"
	"app/services/dumper"
	"app/tests"
	"app/workflows"
)

type mockDest struct {
	id       string
	disk     string
	attempts atomic.Int32
	failUpTo int32
	alwaysErr error
	stored   atomic.Bool
}

func (m *mockDest) ID() string   { return m.id }
func (m *mockDest) Disk() string { return m.disk }
func (m *mockDest) Store(ctx context.Context, backupLogID, tempPath, filename string) (string, error) {
	n := m.attempts.Add(1)
	if m.alwaysErr != nil {
		return "", m.alwaysErr
	}
	if n <= m.failUpTo {
		return "", errors.New("transient upload failure")
	}
	info, err := os.Stat(tempPath)
	if err != nil {
		return "", err
	}
	morph := models.BackupLogMorphType
	logID := backupLogID
	label := m.id
	mime := "application/zip"
	storedPath := "database-backups/" + filename
	rec := models.File{
		Filename:     filename,
		Path:         storedPath,
		Disk:         m.disk,
		Label:        &label,
		MimeType:     &mime,
		SizeBytes:    info.Size(),
		FileableType: &morph,
		FileableID:   &logID,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}
	if err := model.Create(ctx, &rec); err != nil {
		return "", err
	}
	m.stored.Store(true)
	return storedPath, nil
}
func (m *mockDest) DeleteFile(_ context.Context, _ *models.File) error { return nil }
func (m *mockDest) Download(_ context.Context, _ *models.File) *web.Response {
	return web.NoContent()
}

func seedDataSourceAndLog(t *testing.T, ctx context.Context) (models.DataSource, models.BackupLog) {
	t.Helper()
	now := time.Now().UTC()
	ds := models.DataSource{
		Name:      "Prod DB",
		Host:      "127.0.0.1",
		Port:      3306,
		Database:  "prod",
		Username:  "root",
		Password:  crypt.NewEncrypted("secret"),
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := model.Create(ctx, &ds); err != nil {
		t.Fatal(err)
	}
	logRec := models.BackupLog{
		DataSourceID: ds.ID,
		Status:       models.StatusPending,
		Type:         models.BackupTypeManual,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := model.Create(ctx, &logRec); err != nil {
		t.Fatal(err)
	}
	return ds, logRec
}

func makeFakeDumpFn(t *testing.T, tempDir string, calls *atomic.Int32) func(context.Context, dumper.ConnectionSpec, dumper.DumpOptions) (*dumper.BackupResult, error) {
	t.Helper()
	return func(_ context.Context, spec dumper.ConnectionSpec, opts dumper.DumpOptions) (*dumper.BackupResult, error) {
		calls.Add(1)
		subDir := filepath.Join(tempDir, opts.DataSourceID, opts.BackupLogID)
		if err := os.MkdirAll(subDir, 0o750); err != nil {
			return nil, err
		}
		zipPath := filepath.Join(subDir, spec.Database+"_test.zip")
		data := []byte("fake-zip-archive-bytes")
		if err := os.WriteFile(zipPath, data, 0o640); err != nil {
			return nil, err
		}
		return &dumper.BackupResult{
			TempDir:        subDir,
			FullPath:       zipPath,
			Filename:       filepath.Base(zipPath),
			FileSize:       int64(len(data)),
			TablesBackedUp: 3,
		}, nil
	}
}

func advanceUntilEnded(client *laraveltest.Client, run *workflowtest.Run, maxSteps int) *workflowtest.Run {
	for range maxSteps {
		if run.Info().Status.Ended() {
			return run
		}
		client.Travel(2 * time.Minute)
		run = run.Advance()
	}
	return run
}

func TestWorkflowFullSuccessAcrossTwoDestinations(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"BACKUP_DELIVERY_MAX_ATTEMPTS":       "3",
		"BACKUP_DELIVERY_RETRY_BASE_SECONDS": "1",
		"BACKUP_DELIVERY_RETRY_MAX_SECONDS":  "5",
	}))
	ctx := client.Context()
	svc := services.From(ctx)
	tempDir := t.TempDir()

	var dumpCalls atomic.Int32
	destA := &mockDest{id: "local_a", disk: "a"}
	destB := &mockDest{id: "s3_b", disk: "b"}
	svc.Destinations = destinations.NewRegistry(svc.BackupConfig)
	svc.Destinations.Register(destA)
	svc.Destinations.Register(destB)
	svc.DumpFunc = makeFakeDumpFn(t, tempDir, &dumpCalls)

	_, logRec := seedDataSourceAndLog(t, ctx)

	run := workflowtest.Start(client, workflows.RunBackup{BackupLogID: logRec.ID})
	run = advanceUntilEnded(client, run, 5)
	run.AssertCompleted()

	updated, err := model.Find[models.BackupLog](ctx, logRec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != models.StatusCompleted {
		t.Fatalf("expected Completed, got %s", updated.Status)
	}
	if dumpCalls.Load() != 1 || destA.attempts.Load() != 1 || destB.attempts.Load() != 1 {
		t.Fatalf("unexpected call counts: dump=%d A=%d B=%d", dumpCalls.Load(), destA.attempts.Load(), destB.attempts.Load())
	}

	files, err := model.Query[models.File]().
		WhereEq("fileable_type", models.BackupLogMorphType).
		WhereEq("fileable_id", logRec.ID).
		Get(ctx)
	if err != nil || len(files) != 2 {
		t.Fatalf("expected 2 stored file rows with PHP morph type, got %d (err=%v)", len(files), err)
	}
}

func TestWorkflowPartialFailurePreservesGoodDestination(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"BACKUP_DELIVERY_MAX_ATTEMPTS":       "2",
		"BACKUP_DELIVERY_RETRY_BASE_SECONDS": "1",
		"BACKUP_DELIVERY_RETRY_MAX_SECONDS":  "5",
	}))
	ctx := client.Context()
	svc := services.From(ctx)
	tempDir := t.TempDir()

	var dumpCalls atomic.Int32
	destA := &mockDest{id: "local_a", disk: "a"}
	destB := &mockDest{id: "sftp_b", disk: "b", alwaysErr: errors.New("connection refused")}
	svc.Destinations = destinations.NewRegistry(svc.BackupConfig)
	svc.Destinations.Register(destA)
	svc.Destinations.Register(destB)
	svc.DumpFunc = makeFakeDumpFn(t, tempDir, &dumpCalls)

	_, logRec := seedDataSourceAndLog(t, ctx)

	run := workflowtest.Start(client, workflows.RunBackup{BackupLogID: logRec.ID})
	run = advanceUntilEnded(client, run, 8)
	run.AssertCompleted()

	updated, err := model.Find[models.BackupLog](ctx, logRec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != models.StatusPartiallyFailed {
		t.Fatalf("expected Partially Failed, got %s", updated.Status)
	}
	if updated.Warnings == nil || len(updated.Warnings.V) == 0 {
		t.Fatalf("expected warnings to be populated on partial failure")
	}
	if dumpCalls.Load() != 1 || destA.attempts.Load() != 1 || destB.attempts.Load() != 2 {
		t.Fatalf("unexpected call counts: dump=%d A=%d B=%d", dumpCalls.Load(), destA.attempts.Load(), destB.attempts.Load())
	}

	files, err := model.Query[models.File]().
		WhereEq("fileable_type", models.BackupLogMorphType).
		WhereEq("fileable_id", logRec.ID).
		Get(ctx)
	if err != nil || len(files) != 1 || files[0].Disk != "a" {
		t.Fatalf("expected only dest A file to remain, got %+v (err=%v)", files, err)
	}

	// Ensure dest B timeline recorded final failure with retries.
	timelines, err := model.Query[models.BackupLogTimeline]().
		WhereEq("backup_log_id", logRec.ID).
		WhereEq("status", string(models.StatusStoringToDestinations)).
		Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var foundB bool
	for _, tl := range timelines {
		if tl.Metadata != nil && tl.Metadata.V["destination_id"] == "sftp_b" {
			foundB = true
			if tl.Metadata.V["success"] != false || tl.Metadata.V["will_retry"] != false {
				t.Fatalf("unexpected dest B timeline metadata: %+v", tl.Metadata.V)
			}
		}
	}
	if !foundB {
		t.Fatalf("missing destination timeline for sftp_b")
	}
}

func TestWorkflowTransientFailureRetriesOnlyFailingDestination(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"BACKUP_DELIVERY_MAX_ATTEMPTS":       "3",
		"BACKUP_DELIVERY_RETRY_BASE_SECONDS": "1",
		"BACKUP_DELIVERY_RETRY_MAX_SECONDS":  "5",
	}))
	ctx := client.Context()
	svc := services.From(ctx)
	tempDir := t.TempDir()

	var dumpCalls atomic.Int32
	destA := &mockDest{id: "local_a", disk: "a"}
	destB := &mockDest{id: "s3_b", disk: "b", failUpTo: 1}
	svc.Destinations = destinations.NewRegistry(svc.BackupConfig)
	svc.Destinations.Register(destA)
	svc.Destinations.Register(destB)
	svc.DumpFunc = makeFakeDumpFn(t, tempDir, &dumpCalls)

	_, logRec := seedDataSourceAndLog(t, ctx)

	run := workflowtest.Start(client, workflows.RunBackup{BackupLogID: logRec.ID})
	run = advanceUntilEnded(client, run, 8)
	run.AssertCompleted()

	updated, err := model.Find[models.BackupLog](ctx, logRec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != models.StatusCompleted {
		t.Fatalf("expected Completed after transient recovery, got %s", updated.Status)
	}
	if dumpCalls.Load() != 1 {
		t.Fatalf("dump must run exactly once, ran %d times", dumpCalls.Load())
	}
	if destA.attempts.Load() != 1 {
		t.Fatalf("destA must run exactly once, ran %d times", destA.attempts.Load())
	}
	if destB.attempts.Load() != 2 {
		t.Fatalf("destB must retry and succeed on attempt 2, ran %d times", destB.attempts.Load())
	}
}

func TestWorkflowDumpFailureSkipsAllDestinations(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	svc := services.From(ctx)

	destA := &mockDest{id: "local_a", disk: "a"}
	svc.Destinations = destinations.NewRegistry(svc.BackupConfig)
	svc.Destinations.Register(destA)
	svc.DumpFunc = func(_ context.Context, _ dumper.ConnectionSpec, _ dumper.DumpOptions) (*dumper.BackupResult, error) {
		return nil, errors.New("access denied for user")
	}

	_, logRec := seedDataSourceAndLog(t, ctx)

	run := workflowtest.Start(client, workflows.RunBackup{BackupLogID: logRec.ID})
	run = advanceUntilEnded(client, run, 5)
	if run.Info().Status != workflow.Failed {
		t.Fatalf("expected workflow Failed, got %s", run.Info().Status)
	}

	updated, err := model.Find[models.BackupLog](ctx, logRec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != models.StatusFailed {
		t.Fatalf("expected Failed, got %s", updated.Status)
	}
	if destA.attempts.Load() != 0 {
		t.Fatalf("expected 0 destination uploads when dump fails, got %d", destA.attempts.Load())
	}
	if dbCount, _ := model.Query[models.File]().WhereEq("fileable_id", logRec.ID).Count(ctx); dbCount != 0 {
		t.Fatalf("expected 0 files created, got %d", dbCount)
	}
}
