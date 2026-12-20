package feature_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/workflow"

	"app/database/seeders"
	"app/models"
	"app/services"
	"app/services/dumper"
	"app/services/secrets"
	"app/tests"
	"app/workflows"
)

func TestDynamicSettingsOverrideAndSecretMasking(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "master.key")
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SECRETS_KEY_PATH":        keyPath,
		"BACKUP_MEMBERS_CAN_LOCK": "false",
		"SYSTEM_UI_LAYOUT":        "sidebar",
	}))
	ctx := client.Context()

	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	admin := seedUserWithRole(t, ctx, "settings-admin@example.com", "password123", adminRole)

	if err := seeders.SeedSettings(ctx); err != nil {
		t.Fatalf("seed settings failed: %v", err)
	}

	// Add a custom secret setting to verify ML-KEM-1024 encryption & masking.
	now := time.Now().UTC()
	desc := "Test encrypted webhook token"
	secretSetting := models.Setting{
		Key:         "backup.webhook.secret",
		Name:        "Webhook Secret",
		Description: &desc,
		Field:       `{"name":"value","label":"Webhook Secret","type":"secret"}`,
		IsActive:    true,
		IsOpen:      false,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := model.Create(ctx, &secretSetting); err != nil {
		t.Fatalf("create secret setting: %v", err)
	}

	svc := services.From(ctx)
	initialCfg := svc.ResolveConfig(ctx)
	if initialCfg.Members.CanLock {
		t.Fatalf("expected backup.members.can_lock to default to false")
	}

	// Find backup.members.can_lock and update it to true via HTTP handler.
	canLockRec, err := model.Query[models.Setting]().WhereEq("key", "backup.members.can_lock").First(ctx)
	if err != nil {
		t.Fatalf("find backup.members.can_lock: %v", err)
	}
	layoutRec, err := model.Query[models.Setting]().WhereEq("key", "system.ui_layout").First(ctx)
	if err != nil {
		t.Fatalf("find system.ui_layout: %v", err)
	}

	authed := client.ActingAs(&admin)

	res := authed.PutJSON(fmt.Sprintf("/settings/%d", canLockRec.ID), map[string]any{"value": "1"})
	res.AssertRedirect("/settings")

	res = authed.PutJSON(fmt.Sprintf("/settings/%d", layoutRec.ID), map[string]any{"value": "header"})
	res.AssertRedirect("/settings")

	// Immediately reflects via cache invalidation.
	updatedCfg := svc.ResolveConfig(ctx)
	if !updatedCfg.Members.CanLock {
		t.Fatalf("expected backup.members.can_lock to be true after dynamic update")
	}
	if updatedCfg.LayoutStyle != "header" {
		t.Fatalf("expected system.ui_layout to be header, got %q", updatedCfg.LayoutStyle)
	}

	// Encrypt secret setting via HTTP handler.
	res = authed.PutJSON(fmt.Sprintf("/settings/%d", secretSetting.ID), map[string]any{"value": "super-secret-token-123"})
	res.AssertRedirect("/settings")

	reloadedSecret, err := model.Find[models.Setting](ctx, secretSetting.ID)
	if err != nil {
		t.Fatalf("reload secret setting: %v", err)
	}
	if reloadedSecret.Value == nil || !secrets.IsEncrypted(*reloadedSecret.Value) {
		t.Fatalf("expected secret setting to be encrypted with ML-KEM-1024 pqv1 envelope, got %v", reloadedSecret.Value)
	}
	plain, err := svc.Vault.DecryptString(*reloadedSecret.Value)
	if err != nil || plain != "super-secret-token-123" {
		t.Fatalf("decrypt secret setting failed: plain=%q err=%v", plain, err)
	}

	// Blank update must preserve the existing encrypted secret.
	origCiphertext := *reloadedSecret.Value
	res = authed.PutJSON(fmt.Sprintf("/settings/%d", secretSetting.ID), map[string]any{"value": ""})
	res.AssertRedirect("/settings")

	afterBlank, err := model.Find[models.Setting](ctx, secretSetting.ID)
	if err != nil || afterBlank.Value == nil || *afterBlank.Value != origCiphertext {
		t.Fatalf("blank update should have preserved existing encrypted secret")
	}

	// GET /settings and GET /settings/{id}/edit must never leak ciphertext or plaintext.
	idxRes := authed.Get("/settings")
	idxRes.AssertOK().AssertInertia("admin/settings/index")
	if strings.Contains(idxRes.Body, "super-secret-token-123") || strings.Contains(idxRes.Body, "pqv1:") {
		t.Fatalf("settings index leaked secret value or ciphertext")
	}

	editRes := authed.Get(fmt.Sprintf("/settings/%d/edit", secretSetting.ID))
	editRes.AssertOK().AssertInertia("admin/settings/edit")
	if strings.Contains(editRes.Body, "super-secret-token-123") || strings.Contains(editRes.Body, "pqv1:") {
		t.Fatalf("settings edit leaked secret value or ciphertext")
	}
}

func startNamedMockS3(t *testing.T, bucket string) (*httptest.Server, *sync.Mutex, map[string][]byte) {
	t.Helper()
	var mu sync.Mutex
	objects := map[string][]byte{}
	prefix := "/" + bucket + "/"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, prefix)
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			objects[key] = body
			w.Header().Set("ETag", `"mock-etag"`)
			w.WriteHeader(http.StatusOK)
		case http.MethodHead:
			body, ok := objects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Header().Set("Content-Type", "application/zip")
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected method: "+r.Method, http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &mu, objects
}

func TestMultipleDBDestinationsS3AndKeyOnlySFTPWorkflow(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "master.key")
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SECRETS_KEY_PATH": keyPath,
	}))
	ctx := client.Context()
	svc := services.From(ctx)

	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	admin := seedUserWithRole(t, ctx, "dest-wf-admin@example.com", "password123", adminRole)
	authed := client.ActingAs(&admin)

	// Start two distinct S3 buckets + one in-process SFTP server (Ed25519 key auth only).
	s3A, muA, objA := startNamedMockS3(t, "bucket-alpha")
	s3B, muB, objB := startNamedMockS3(t, "bucket-beta")

	sftpRoot := t.TempDir()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	pemBlock, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	privateKeyPEM := string(pem.EncodeToMemory(pemBlock))

	sftpHost, sftpPort, stopSFTP := startInProcessSFTPServer(t, sftpRoot, "sftpbackup", "should-never-be-used", sshPub)
	defer stopSFTP()

	// 1. SFTP creation without an SSH private key MUST be rejected (SSH key only).
	badSFTP := authed.From("/destinations/create").PostJSON("/destinations", map[string]any{
		"name":      "Bad Password SFTP",
		"driver":    "sftp",
		"disk":      "sftp_bad",
		"path":      "backups",
		"is_active": true,
		"host":      sftpHost,
		"port":      sftpPort,
		"username":  "sftpbackup",
		"root":      sftpRoot,
	})
	badSFTP.AssertRedirectBack()
	countBad, _ := model.Query[models.BackupDestination]().WhereEq("disk", "sftp_bad").Count(ctx)
	if countBad != 0 {
		t.Fatalf("expected SFTP destination without private key to be rejected")
	}

	// 2. Create two S3 destinations + one key-only SFTP destination via HTTP endpoints.
	for _, payload := range []map[string]any{
		{
			"name":                    "S3 Alpha",
			"driver":                  "s3",
			"disk":                    "s3_alpha",
			"path":                    "alpha-backups",
			"is_active":               true,
			"bucket":                  "bucket-alpha",
			"region":                  "us-east-1",
			"endpoint":                s3A.URL,
			"use_path_style_endpoint": true,
			"access_key_id":           "AKIA-ALPHA",
			"secret_access_key":       "SECRET-ALPHA",
		},
		{
			"name":                    "S3 Beta",
			"driver":                  "s3",
			"disk":                    "s3_beta",
			"path":                    "beta-backups",
			"is_active":               true,
			"bucket":                  "bucket-beta",
			"region":                  "ap-southeast-1",
			"endpoint":                s3B.URL,
			"use_path_style_endpoint": true,
			"access_key_id":           "AKIA-BETA",
			"secret_access_key":       "SECRET-BETA",
		},
		{
			"name":        "SFTP Vault",
			"driver":      "sftp",
			"disk":        "sftp_vault",
			"path":        "remote-backups",
			"is_active":   true,
			"host":        sftpHost,
			"port":        sftpPort,
			"username":    "sftpbackup",
			"root":        sftpRoot,
			"private_key": privateKeyPEM,
		},
	} {
		r := authed.PostJSON("/destinations", payload)
		r.AssertRedirect("/destinations")
	}

	allDests, err := model.Query[models.BackupDestination]().OrderBy("disk").Get(ctx)
	if err != nil || len(allDests) != 3 {
		t.Fatalf("expected 3 DB destinations, got %d (err=%v)", len(allDests), err)
	}
	for _, d := range allDests {
		if d.EncryptedSecrets == nil || !secrets.IsEncrypted(*d.EncryptedSecrets) {
			t.Fatalf("destination %s secrets are not encrypted with ML-KEM-1024", d.Disk)
		}
		if strings.Contains(*d.EncryptedSecrets, "SECRET-") || strings.Contains(*d.EncryptedSecrets, "OPENSSH PRIVATE KEY") {
			t.Fatalf("destination %s leaked plaintext secret into DB column", d.Disk)
		}
	}

	// 3. Test live connection endpoint on saved SFTP destination.
	var sftpDest models.BackupDestination
	for _, d := range allDests {
		if d.Disk == "sftp_vault" {
			sftpDest = d
		}
	}
	testRes := authed.PostJSON("/destinations/"+sftpDest.ID+"/test", map[string]any{})
	testRes.AssertOK()
	var testJSON map[string]any
	if err := json.Unmarshal([]byte(testRes.Body), &testJSON); err != nil || testJSON["success"] != true {
		t.Fatalf("expected SFTP connection test to succeed, got %s", testRes.Body)
	}

	// 4. Run full RunBackup workflow -> must upload concurrently to BOTH S3 buckets AND SFTP!
	payloadBytes := []byte("PK\x03\x04multi-destination-workflow-test-payload")
	svc.DumpFunc = func(_ context.Context, _ dumper.ConnectionSpec, opts dumper.DumpOptions) (*dumper.BackupResult, error) {
		tempDir := t.TempDir()
		fullPath := filepath.Join(tempDir, "multi_test.zip")
		if err := os.WriteFile(fullPath, payloadBytes, 0o600); err != nil {
			return nil, err
		}
		return &dumper.BackupResult{
			TempDir:        tempDir,
			FullPath:       fullPath,
			Filename:       "multi_test.zip",
			FileSize:       int64(len(payloadBytes)),
			TablesBackedUp: 3,
		}, nil
	}

	now := time.Now().UTC()
	ds := models.DataSource{
		Name: "Multi Dest DB", Host: "127.0.0.1", Port: 3306, Database: "multidb",
		Username: "root", Password: crypt.NewEncrypted("pw"), IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(ctx, &ds); err != nil {
		t.Fatal(err)
	}
	logRec := models.BackupLog{
		DataSourceID: ds.ID, Status: models.StatusPending, Type: models.BackupTypeManual,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(ctx, &logRec); err != nil {
		t.Fatal(err)
	}

	if _, err := workflow.Start(ctx, workflows.RunBackup{BackupLogID: logRec.ID}); err != nil {
		t.Fatalf("workflow.Start failed: %v", err)
	}

	finished, err := model.Find[models.BackupLog](ctx, logRec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != models.StatusCompleted {
		t.Fatalf("expected workflow Completed, got %s (errors=%v warnings=%v)", finished.Status, finished.Errors, finished.Warnings)
	}

	muA.Lock()
	alphaBytes := objA["alpha-backups/multi_test.zip"]
	muA.Unlock()
	if !bytes.Equal(alphaBytes, payloadBytes) {
		t.Fatalf("S3 Alpha missing expected archive")
	}

	muB.Lock()
	betaBytes := objB["beta-backups/multi_test.zip"]
	muB.Unlock()
	if !bytes.Equal(betaBytes, payloadBytes) {
		t.Fatalf("S3 Beta missing expected archive")
	}

	sftpUploaded, err := os.ReadFile(filepath.Join(sftpRoot, "remote-backups", "multi_test.zip"))
	if err != nil || !bytes.Equal(sftpUploaded, payloadBytes) {
		t.Fatalf("SFTP Vault missing expected archive (err=%v)", err)
	}

	// 5. Deleting a destination that still has backup files must be prevented (not deleted).
	delRes := authed.Delete("/destinations/" + sftpDest.ID)
	delRes.AssertRedirect("/destinations")
	if _, err := model.Find[models.BackupDestination](ctx, sftpDest.ID); err != nil {
		t.Fatalf("destination with active files should not have been deleted")
	}

	// 6. Disabling SFTP destination excludes it from All() for new backups,
	// while FromFile still resolves it for existing files!
	toggleRes := authed.PostJSON("/destinations/"+sftpDest.ID+"/toggle", map[string]any{})
	toggleRes.AssertRedirect("/destinations")

	reg := svc.ResolveDestinations(ctx)
	if len(reg.All()) != 2 {
		t.Fatalf("expected 2 active destinations after disabling SFTP, got %d", len(reg.All()))
	}
	sftpFile, err := model.Query[models.File]().WhereEq("disk", "sftp_vault").First(ctx)
	if err != nil {
		t.Fatalf("find sftp file record: %v", err)
	}
	resolvedDest, err := reg.FromFile(&sftpFile)
	if err != nil || resolvedDest.Disk() != "sftp_vault" {
		t.Fatalf("expected disabled destination to still resolve via FromFile, got err=%v", err)
	}
}
