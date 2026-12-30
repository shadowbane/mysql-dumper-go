package feature_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/services/backupconfig"
	"app/services/updater"
	"app/tests"
)

func TestSystemUpdateEndpointsAndAuthorization(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	svc := services.From(ctx)

	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	memberRole := seedRole(t, ctx, "Member", "member")
	admin := seedUserWithRole(t, ctx, "update-admin@example.com", "pw", adminRole)
	member := seedUserWithRole(t, ctx, "update-member@example.com", "pw", memberRole)

	// Member cannot check or apply system updates.
	client.ActingAs(&member).GetJSON("/system/update").AssertForbidden()
	client.ActingAs(&member).PostJSON("/system/update", nil).AssertForbidden()

	// Set up mock GitHub release server + temp executable.
	baseDir := t.TempDir()
	execPath := filepath.Join(baseDir, "mysql-dumper-go")
	if err := os.WriteFile(execPath, []byte("v2.3.0-bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	binContent := []byte("v2.4.0-bin")
	_ = tw.WriteHeader(&tar.Header{Name: "mysql-dumper-go", Mode: 0o755, Size: int64(len(binContent))})
	_, _ = tw.Write(binContent)
	_ = tw.Close()
	_ = gz.Close()

	assetName := "mysql-dumper-go_v2.4.0_linux_amd64.tar.gz"
	sum := sha256.Sum256(buf.Bytes())
	checksums := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/shadowbane/mysql-dumper-go/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v2.4.0",
				"html_url": "https://github.com/shadowbane/mysql-dumper-go/releases/tag/v2.4.0",
				"body":     "New release",
				"assets": []map[string]any{
					{"name": assetName, "size": buf.Len(), "browser_download_url": srv.URL + "/dl/" + assetName},
					{"name": "checksums.txt", "size": len(checksums), "browser_download_url": srv.URL + "/dl/checksums.txt"},
				},
			})
		case "/dl/" + assetName:
			_, _ = w.Write(buf.Bytes())
		case "/dl/checksums.txt":
			_, _ = w.Write([]byte(checksums))
		}
	}))
	defer srv.Close()

	var restarted atomic.Bool
	svc.Updater = &updater.Updater{
		Config: backupconfig.UpdateConfig{
			Enabled:    true,
			GitHubRepo: "shadowbane/mysql-dumper-go",
			APIBaseURL: srv.URL,
		},
		CurrentVersion: "v2.3.0",
		BasePath:       baseDir,
		ExecPath:       execPath,
		GOOS:                   "linux",
		GOARCH:                 "amd64",
		ProcessManagerOverride: updater.ProcessManagerStandalone,
		HTTPClient:             srv.Client(),
		RestartFunc:    func() { restarted.Store(true) },
		RunBinaryCmd:   func(_ context.Context, _ string, _ ...string) ([]byte, error) { return []byte("ok"), nil },
	}

	authedAdmin := client.ActingAs(&admin)
	statusRes := authedAdmin.GetJSON("/system/update?refresh=1")
	statusRes.AssertOK()
	if !strings.Contains(statusRes.Body, `"latest_version":"v2.4.0"`) || !strings.Contains(statusRes.Body, `"can_self_update":true`) || !strings.Contains(statusRes.Body, `"process_manager":"standalone"`) || !strings.Contains(statusRes.Body, `"manual_worker_restart_required":true`) {
		t.Fatalf("unexpected system update status response: %s", statusRes.Body)
	}

	applyRes := authedAdmin.PostJSON("/system/update", nil)
	applyRes.AssertOK()
	if !strings.Contains(applyRes.Body, `"to_version":"v2.4.0"`) || !strings.Contains(applyRes.Body, `"restarting":true`) {
		t.Fatalf("unexpected system update apply response: %s", applyRes.Body)
	}

	gotBin, _ := os.ReadFile(execPath)
	if string(gotBin) != "v2.4.0-bin" {
		t.Fatalf("expected updated binary, got %q", string(gotBin))
	}

	logs, err := model.Query[models.ActivityLog]().WhereEq("event", "updated_binary").Get(ctx)
	if err != nil || len(logs) != 1 {
		t.Fatalf("expected 1 updated_binary audit log, got %d (err=%v)", len(logs), err)
	}
}

func TestSystemUpdateDisabledInLocalEnvironment(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV": "local",
	}))
	ctx := client.Context()
	svc := services.From(ctx)

	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	admin := seedUserWithRole(t, ctx, "local-admin@example.com", "pw", adminRole)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/shadowbane/mysql-dumper-go/releases/latest" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v2.5.1",
				"html_url": "https://github.com/shadowbane/mysql-dumper-go/releases/tag/v2.5.1",
				"body":     "### Fixed\n- Example note",
				"assets":   []map[string]any{},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	svc.Updater = &updater.Updater{
		Config: backupconfig.UpdateConfig{
			Enabled:    true,
			GitHubRepo: "shadowbane/mysql-dumper-go",
			APIBaseURL: srv.URL,
		},
		CurrentVersion: "dev",
		BasePath:       t.TempDir(),
		ExecPath:       filepath.Join(t.TempDir(), "mysql-dumper-go"),
		HTTPClient:     srv.Client(),
	}

	authedAdmin := client.ActingAs(&admin)
	authedAdmin.Get("/settings").
		AssertOK().
		AssertInertia("admin/settings/index")

	res := authedAdmin.GetJSON("/system/update?refresh=1")
	res.AssertOK()
	if !strings.Contains(res.Body, `"latest_version":"v2.5.1"`) ||
		!strings.Contains(res.Body, `"release_notes":"### Fixed\n- Example note"`) ||
		!strings.Contains(res.Body, `"can_self_update":false`) ||
		!strings.Contains(res.Body, `"Auto-update is disabled in the local development environment."`) {
		t.Fatalf("expected release notes visible with disabled local auto-update, got: %s", res.Body)
	}

	authedAdmin.PostJSON("/system/update", nil).AssertStatus(http.StatusUnprocessableEntity)
}
