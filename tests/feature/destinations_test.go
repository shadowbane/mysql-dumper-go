package feature_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/services/backupconfig"
	"app/services/destinations"
	"app/tests"
)

func seedBackupLogForDestTest(t *testing.T, ctx *laraveltest.Client) (models.User, models.BackupLog) {
	t.Helper()
	c := ctx.Context()
	adminRole := seedRole(t, c, "Administrator", "administrator")
	admin := seedUserWithRole(t, c, "dest-admin@example.com", "password123", adminRole)
	now := time.Now().UTC()
	ds := models.DataSource{
		Name: "Dest DS", Host: "127.0.0.1", Port: 3306, Database: "destdb",
		Username: "root", Password: crypt.NewEncrypted("pw"), IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(c, &ds); err != nil {
		t.Fatal(err)
	}
	logRec := models.BackupLog{
		DataSourceID: ds.ID, Status: models.StatusRunning, Type: models.BackupTypeManual,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(c, &logRec); err != nil {
		t.Fatal(err)
	}
	return admin, logRec
}

func TestS3DestinationStoreDownloadAndDelete(t *testing.T) {
	var (
		mu       sync.Mutex
		objects  = map[string][]byte{}
		mismatch = false
	)
	mockS3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/test-bucket/")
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
			size := len(body)
			if mismatch {
				size++
			}
			w.Header().Set("Content-Length", strconv.Itoa(size))
			w.Header().Set("Content-Type", "application/zip")
			w.WriteHeader(http.StatusOK)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected method: "+r.Method, http.StatusMethodNotAllowed)
		}
	}))
	defer mockS3.Close()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"AWS_BUCKET":                  "test-bucket",
		"AWS_DEFAULT_REGION":          "us-east-1",
		"AWS_ENDPOINT":                mockS3.URL,
		"AWS_USE_PATH_STYLE_ENDPOINT": "true",
		"AWS_ACCESS_KEY_ID":           "test-key",
		"AWS_SECRET_ACCESS_KEY":       "test-secret",
	}))
	ctx := client.Context()
	_, logRec := seedBackupLogForDestTest(t, client)

	payload := []byte("PK\x03\x04fake-zip-archive-for-s3-driver-test")
	sum := md5.Sum(payload)
	wantMD5 := hex.EncodeToString(sum[:])

	tempFile := filepath.Join(t.TempDir(), "backup.zip")
	if err := os.WriteFile(tempFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	dest := destinations.NewS3("s3", "database-backups")
	storedPath, err := dest.Store(ctx, logRec.ID, tempFile, "backup.zip")
	if err != nil {
		t.Fatalf("S3 Store failed: %v", err)
	}
	if storedPath != "database-backups/backup.zip" {
		t.Fatalf("unexpected stored path: %q", storedPath)
	}

	mu.Lock()
	gotObj, ok := objects[storedPath]
	mu.Unlock()
	if !ok || !bytes.Equal(gotObj, payload) {
		t.Fatalf("mock S3 object missing or corrupted")
	}

	files, err := model.Query[models.File]().WhereEq("fileable_id", logRec.ID).Get(ctx)
	if err != nil || len(files) != 1 {
		t.Fatalf("expected 1 file record, got %d (err=%v)", len(files), err)
	}
	if files[0].Disk != "s3" || files[0].Hash == nil || *files[0].Hash != wantMD5 || files[0].SizeBytes != int64(len(payload)) {
		t.Fatalf("unexpected file record: %+v", files[0])
	}

	// Verify Download generates a presigned S3 URL redirect.
	res := dest.Download(ctx, &files[0])
	if res == nil {
		t.Fatalf("expected download response, got nil")
	}

	// Verify DeleteFile removes the S3 object and soft-deletes the DB record.
	if err := dest.DeleteFile(ctx, &files[0]); err != nil {
		t.Fatalf("S3 DeleteFile failed: %v", err)
	}
	mu.Lock()
	_, stillExists := objects[storedPath]
	mu.Unlock()
	if stillExists {
		t.Fatalf("expected S3 object to be deleted")
	}
	reloaded, _ := model.Find[models.File](ctx, files[0].ID)
	if reloaded.DeletedAt == nil {
		t.Fatalf("expected file record to be soft-deleted")
	}

	// Verify size mismatch triggers rollback deletion in S3.
	mismatch = true
	if _, err := dest.Store(ctx, logRec.ID, tempFile, "bad.zip"); err == nil {
		t.Fatalf("expected size mismatch error")
	}
	mu.Lock()
	_, badExists := objects["database-backups/bad.zip"]
	mu.Unlock()
	if badExists {
		t.Fatalf("expected mismatched S3 object to be rolled back")
	}
}

func startInProcessSFTPServer(t *testing.T, rootDir, wantUser, wantPass string, authorizedPub ssh.PublicKey) (host string, port int, stop func()) {
	t.Helper()

	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}

	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == wantUser && string(pass) == wantPass && wantPass != "" {
				return nil, nil
			}
			return nil, os.ErrPermission
		},
		PublicKeyCallback: func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if authorizedPub != nil && c.User() == wantUser && bytes.Equal(key.Marshal(), authorizedPub.Marshal()) {
				return nil, nil
			}
			return nil, os.ErrPermission
		},
	}
	cfg.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().(*net.TCPAddr)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(nc net.Conn) {
				defer nc.Close()
				_, chans, reqs, err := ssh.NewServerConn(nc, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for newCh := range chans {
					if newCh.ChannelType() != "session" {
						_ = newCh.Reject(ssh.UnknownChannelType, "unknown channel type")
						continue
					}
					ch, chReqs, err := newCh.Accept()
					if err != nil {
						continue
					}
					go func(in <-chan *ssh.Request) {
						for req := range in {
							ok := req.Type == "subsystem" && len(req.Payload) >= 4 && string(req.Payload[4:]) == "sftp"
							_ = req.Reply(ok, nil)
						}
					}(chReqs)
					srv, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(rootDir))
					if err != nil {
						_ = ch.Close()
						continue
					}
					_ = srv.Serve()
					_ = srv.Close()
				}
			}(conn)
		}
	}()

	return "127.0.0.1", addr.Port, func() { _ = ln.Close() }
}

func TestSFTPDestinationKeyAndPasswordAuth(t *testing.T) {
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
	keyPath := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(pemBlock), 0o600); err != nil {
		t.Fatal(err)
	}

	host, port, stop := startInProcessSFTPServer(t, sftpRoot, "backupuser", "s3cr3t", sshPub)
	defer stop()

	client := tests.New(t)
	ctx := client.Context()
	_, logRec := seedBackupLogForDestTest(t, client)

	payload := []byte("PK\x03\x04fake-zip-archive-for-sftp-driver-test")
	sum := md5.Sum(payload)
	wantMD5 := hex.EncodeToString(sum[:])

	tempFile := filepath.Join(t.TempDir(), "sftp-backup.zip")
	if err := os.WriteFile(tempFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Public key auth: Store -> verify on disk -> DeleteFile
	keyDest := destinations.NewSftp("sftp", "database-backups", backupconfig.SFTPConfig{
		Host:       host,
		Port:       port,
		Username:   "backupuser",
		PrivateKey: keyPath,
		Root:       sftpRoot,
		Timeout:    5 * time.Second,
	})
	relPath, err := keyDest.Store(ctx, logRec.ID, tempFile, "key-backup.zip")
	if err != nil {
		t.Fatalf("SFTP key-auth Store failed: %v", err)
	}
	diskBytes, err := os.ReadFile(filepath.Join(sftpRoot, relPath))
	if err != nil || !bytes.Equal(diskBytes, payload) {
		t.Fatalf("uploaded SFTP file missing or corrupted (err=%v)", err)
	}
	files, err := model.Query[models.File]().WhereEq("fileable_id", logRec.ID).Get(ctx)
	if err != nil || len(files) != 1 || files[0].Disk != "sftp" || *files[0].Hash != wantMD5 {
		t.Fatalf("unexpected SFTP file record: %+v (err=%v)", files, err)
	}
	if err := keyDest.DeleteFile(ctx, &files[0]); err != nil {
		t.Fatalf("SFTP DeleteFile failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sftpRoot, relPath)); !os.IsNotExist(err) {
		t.Fatalf("expected remote SFTP file to be deleted")
	}

	// 2. Password auth: Store succeeds end-to-end
	pwDest := destinations.NewSftp("sftp", "database-backups", backupconfig.SFTPConfig{
		Host:     host,
		Port:     port,
		Username: "backupuser",
		Password: "s3cr3t",
		Root:     sftpRoot,
		Timeout:  5 * time.Second,
	})
	relPath2, err := pwDest.Store(ctx, logRec.ID, tempFile, "pw-backup.zip")
	if err != nil {
		t.Fatalf("SFTP password-auth Store failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sftpRoot, relPath2)); err != nil {
		t.Fatalf("expected password-auth uploaded file on disk: %v", err)
	}

	// 3. Missing private key surfaces clear error instead of silent swallow
	missingKeyDest := destinations.NewSftp("sftp", "database-backups", backupconfig.SFTPConfig{
		Host:       host,
		Port:       port,
		Username:   "backupuser",
		PrivateKey: filepath.Join(t.TempDir(), "does-not-exist"),
		Root:       sftpRoot,
		Timeout:    5 * time.Second,
	})
	if _, err := missingKeyDest.Store(ctx, logRec.ID, tempFile, "fail.zip"); err == nil || !strings.Contains(err.Error(), "read private key") {
		t.Fatalf("expected clear missing private key error, got: %v", err)
	}
}

func TestDownloadsRestrictedToS3Only(t *testing.T) {
	mockS3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer mockS3.Close()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"BACKUP_DESTINATIONS": `[{"class":"local","disk":"local","path":"database-backups"},{"class":"s3","disk":"s3","path":"database-backups"},{"class":"sftp","disk":"sftp","path":"database-backups"}]`,
		"AWS_BUCKET":                  "dl-bucket",
		"AWS_DEFAULT_REGION":          "us-east-1",
		"AWS_ENDPOINT":                mockS3.URL,
		"AWS_USE_PATH_STYLE_ENDPOINT": "true",
		"AWS_ACCESS_KEY_ID":           "test-key",
		"AWS_SECRET_ACCESS_KEY":       "test-secret",
	}))
	ctx := client.Context()
	admin, logRec := seedBackupLogForDestTest(t, client)

	morph := models.BackupLogMorphType
	logID := logRec.ID
	now := time.Now().UTC()
	makeFile := func(disk string) models.File {
		lbl := disk
		f := models.File{
			Filename:     disk + ".zip",
			Path:         "database-backups/" + disk + ".zip",
			Disk:         disk,
			Label:        &lbl,
			SizeBytes:    128,
			FileableType: &morph,
			FileableID:   &logID,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := model.Create(ctx, &f); err != nil {
			t.Fatal(err)
		}
		return f
	}

	localFile := makeFile("local")
	sftpFile := makeFile("sftp")
	s3File := makeFile("s3")

	authed := client.ActingAs(&admin)

	// Local and SFTP downloads must be forbidden (403).
	authed.Get("/backup-logs/" + logRec.ID + "/files/" + localFile.ID + "/download").AssertForbidden()
	authed.Get("/backup-logs/" + logRec.ID + "/files/" + sftpFile.ID + "/download").AssertForbidden()

	// S3 download returns a presigned redirect (non-403).
	s3Resp := authed.Get("/backup-logs/" + logRec.ID + "/files/" + s3File.ID + "/download")
	if s3Resp.Status == http.StatusForbidden {
		t.Fatalf("expected S3 download to be allowed, got 403")
	}
}

func TestDestinationsIndexIncludesStorageUsage(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	admin, logRec := seedBackupLogForDestTest(t, client)
	now := time.Now().UTC()

	s3Dest := models.BackupDestination{
		Name:      "YV Backup S3",
		Driver:    models.DestinationDriverS3,
		Disk:      "s3",
		Path:      "database-backups",
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := model.Create(ctx, &s3Dest); err != nil {
		t.Fatal(err)
	}

	sftpDest := models.BackupDestination{
		Name:      "SFTP on Vitka",
		Driver:    models.DestinationDriverSFTP,
		Disk:      "sftp",
		Path:      "database-backups",
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := model.Create(ctx, &sftpDest); err != nil {
		t.Fatal(err)
	}

	morph := models.BackupLogMorphType
	logID := logRec.ID
	deletedAt := now
	files := []models.File{
		{
			Filename:     "b1.zip",
			Path:         "database-backups/b1.zip",
			Disk:         "s3",
			SizeBytes:    1024,
			FileableType: &morph,
			FileableID:   &logID,
			CreatedAt:    now,
			UpdatedAt:    now,
		},
		{
			Filename:     "b2.zip",
			Path:         "database-backups/b2.zip",
			Disk:         "s3",
			SizeBytes:    2048,
			FileableType: &morph,
			FileableID:   &logID,
			CreatedAt:    now,
			UpdatedAt:    now,
		},
		{
			Filename:     "deleted.zip",
			Path:         "database-backups/deleted.zip",
			Disk:         "s3",
			SizeBytes:    999999,
			FileableType: &morph,
			FileableID:   &logID,
			CreatedAt:    now,
			UpdatedAt:    now,
			DeletedAt:    &deletedAt,
		},
	}
	for i := range files {
		if err := model.Create(ctx, &files[i]); err != nil {
			t.Fatal(err)
		}
	}

	res := client.ActingAs(&admin).Get("/destinations")
	res.AssertOK()

	for _, want := range []string{
		`"storage_bytes":3072`,
		`"human_storage_size":"3.00 KB"`,
		`"files_count":2`,
		`"storage_bytes":0`,
		`"human_storage_size":"0 B"`,
		`"files_count":0`,
	} {
		if !strings.Contains(res.Body, want) {
			t.Fatalf("expected destinations response to contain %s, body: %s", want, res.Body)
		}
	}
}

func TestDestinationCapacityEndpoint(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	admin, _ := seedBackupLogForDestTest(t, client)
	now := time.Now().UTC()

	localCfg := db.NewJSON(models.DestinationConfigJSON{
		Root: t.TempDir(),
	})
	localDest := models.BackupDestination{
		Name:      "Local Disk",
		Driver:    models.DestinationDriverLocal,
		Disk:      "local-cap",
		Path:      "backups",
		IsActive:  true,
		Config:    &localCfg,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := model.Create(ctx, &localDest); err != nil {
		t.Fatal(err)
	}

	s3Cfg := db.NewJSON(models.DestinationConfigJSON{
		Bucket: "my-bucket",
		Region: "ap-southeast-1",
	})
	s3Dest := models.BackupDestination{
		Name:      "S3 Disk",
		Driver:    models.DestinationDriverS3,
		Disk:      "s3-cap",
		Path:      "backups",
		IsActive:  true,
		Config:    &s3Cfg,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := model.Create(ctx, &s3Dest); err != nil {
		t.Fatal(err)
	}

	authed := client.ActingAs(&admin)

	capRes := authed.GetJSON("/destinations/" + localDest.ID + "/capacity")
	capRes.AssertOK()
	for _, want := range []string{`"total_bytes":`, `"available_bytes":`, `"human_available":`, `"human_total":`} {
		if !strings.Contains(capRes.Body, want) {
			t.Fatalf("expected capacity JSON to contain %s, body: %s", want, capRes.Body)
		}
	}

	// Subsequent /destinations index includes the cached storage_capacity.
	indexRes := authed.Get("/destinations")
	indexRes.AssertOK()
	if !strings.Contains(indexRes.Body, `"storage_capacity":{`) {
		t.Fatalf("expected /destinations to include cached storage_capacity, body: %s", indexRes.Body)
	}

	// S3 capacity check returns 422.
	authed.GetJSON("/destinations/" + s3Dest.ID + "/capacity").AssertStatus(http.StatusUnprocessableEntity)
}
