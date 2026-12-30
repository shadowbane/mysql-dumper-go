package updater_test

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
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app/services/backupconfig"
	"app/services/updater"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v2.3.0", "v2.4.0", -1},
		{"v2.4.0", "v2.4.0", 0},
		{"v2.4.1", "v2.4.0", 1},
		{"2.3.0", "v2.3.1", -1},
		{"dev", "v2.3.0", -1},
		{"v2.3.0", "dev", 1},
		{"v2.4.0-rc1", "v2.4.0", -1},
	}
	for _, tc := range cases {
		if got := updater.CompareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func makeTarGz(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range entries {
		mode := int64(0o644)
		if name == "mysql-dumper-go" {
			mode = 0o755
		}
		if err := tw.WriteHeader(&tar.Header{
			Name: name,
			Mode: mode,
			Size: int64(len(content)),
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUpdaterCheckAndApply(t *testing.T) {
	baseDir := t.TempDir()
	binDir := filepath.Join(baseDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	execPath := filepath.Join(binDir, "mysql-dumper-go")
	if err := os.WriteFile(execPath, []byte("old-binary-v2.3.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldBuild := filepath.Join(baseDir, "public", "build")
	if err := os.MkdirAll(oldBuild, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldBuild, "manifest.json"), []byte(`{"old":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	assetName := "mysql-dumper-go_v2.4.0_linux_amd64.tar.gz"
	archiveBytes := makeTarGz(t, map[string]string{
		"mysql-dumper-go":            "new-binary-v2.4.0",
		"public/build/manifest.json": `{"new":true}`,
		"public/build/assets/app.js": "console.log('v2.4.0');",
	})
	sum := sha256.Sum256(archiveBytes)
	checksumsBody := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/shadowbane/mysql-dumper-go/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v2.4.0",
				"html_url":     "https://github.com/shadowbane/mysql-dumper-go/releases/tag/v2.4.0",
				"body":         "Release v2.4.0 notes",
				"published_at": "2026-12-29T00:00:00Z",
				"assets": []map[string]any{
					{"name": assetName, "size": len(archiveBytes), "browser_download_url": srv.URL + "/dl/" + assetName},
					{"name": "checksums.txt", "size": len(checksumsBody), "browser_download_url": srv.URL + "/dl/checksums.txt"},
				},
			})
		case "/dl/" + assetName:
			_, _ = w.Write(archiveBytes)
		case "/dl/checksums.txt":
			_, _ = w.Write([]byte(checksumsBody))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var restarted atomic.Bool
	var cmds []string
	u := &updater.Updater{
		Config: backupconfig.UpdateConfig{
			Enabled:    true,
			GitHubRepo: "shadowbane/mysql-dumper-go",
			APIBaseURL: srv.URL,
		},
		CurrentVersion: "v2.3.0",
		BasePath:       baseDir,
		ExecPath:       execPath,
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
		RestartFunc: func() {
			restarted.Store(true)
		},
		RunBinaryCmd: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			cmds = append(cmds, strings.Join(args, " "))
			return []byte("ok"), nil
		},
	}

	st, err := u.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if !st.UpdateAvailable || !st.CanSelfUpdate || st.LatestVersion != "v2.4.0" {
		t.Fatalf("unexpected status: %+v", st)
	}

	res, err := u.Apply(context.Background())
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if res.FromVersion != "v2.3.0" || res.ToVersion != "v2.4.0" || !res.Restarting {
		t.Fatalf("unexpected apply result: %+v", res)
	}

	gotBin, err := os.ReadFile(execPath)
	if err != nil || string(gotBin) != "new-binary-v2.4.0" {
		t.Fatalf("expected swapped binary content, got %q (err=%v)", string(gotBin), err)
	}
	gotManifest, err := os.ReadFile(filepath.Join(oldBuild, "manifest.json"))
	if err != nil || string(gotManifest) != `{"new":true}` {
		t.Fatalf("expected swapped manifest.json, got %q (err=%v)", string(gotManifest), err)
	}
	if len(cmds) != 2 || cmds[0] != "list" || cmds[1] != "migrate --force --seed" {
		t.Fatalf("expected smoke test + migrate commands, got %v", cmds)
	}
}

func TestUpdaterRejectsChecksumMismatchAndPathTraversal(t *testing.T) {
	t.Run("checksum mismatch leaves existing binary untouched", func(t *testing.T) {
		baseDir := t.TempDir()
		execPath := filepath.Join(baseDir, "mysql-dumper-go")
		if err := os.WriteFile(execPath, []byte("original"), 0o755); err != nil {
			t.Fatal(err)
		}

		assetName := "mysql-dumper-go_v2.4.0_linux_amd64.tar.gz"
		archiveBytes := makeTarGz(t, map[string]string{"mysql-dumper-go": "tampered"})
		badChecksums := fmt.Sprintf("%s  %s\n", strings.Repeat("0", 64), assetName)

		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/shadowbane/mysql-dumper-go/releases/latest":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"tag_name": "v2.4.0",
					"assets": []map[string]any{
						{"name": assetName, "size": len(archiveBytes), "browser_download_url": srv.URL + "/dl/" + assetName},
						{"name": "checksums.txt", "size": len(badChecksums), "browser_download_url": srv.URL + "/dl/checksums.txt"},
					},
				})
			case "/dl/" + assetName:
				_, _ = w.Write(archiveBytes)
			case "/dl/checksums.txt":
				_, _ = w.Write([]byte(badChecksums))
			}
		}))
		defer srv.Close()

		u := &updater.Updater{
			Config:         backupconfig.UpdateConfig{Enabled: true, GitHubRepo: "shadowbane/mysql-dumper-go", APIBaseURL: srv.URL},
			CurrentVersion: "v2.3.0",
			BasePath:       baseDir,
			ExecPath:       execPath,
			GOOS:           "linux",
			GOARCH:         "amd64",
			HTTPClient:     srv.Client(),
		}

		if _, err := u.Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
			t.Fatalf("expected checksum mismatch error, got %v", err)
		}
		got, _ := os.ReadFile(execPath)
		if string(got) != "original" {
			t.Fatalf("binary should not be modified on checksum failure, got %q", string(got))
		}
	})

	t.Run("path traversal in archive is rejected", func(t *testing.T) {
		baseDir := t.TempDir()
		execPath := filepath.Join(baseDir, "mysql-dumper-go")
		if err := os.WriteFile(execPath, []byte("original"), 0o755); err != nil {
			t.Fatal(err)
		}

		assetName := "mysql-dumper-go_v2.4.0_linux_amd64.tar.gz"
		archiveBytes := makeTarGz(t, map[string]string{
			"../escaped":      "evil",
			"mysql-dumper-go": "new",
		})
		sum := sha256.Sum256(archiveBytes)
		checksums := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/shadowbane/mysql-dumper-go/releases/latest":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"tag_name": "v2.4.0",
					"assets": []map[string]any{
						{"name": assetName, "size": len(archiveBytes), "browser_download_url": srv.URL + "/dl/" + assetName},
						{"name": "checksums.txt", "size": len(checksums), "browser_download_url": srv.URL + "/dl/checksums.txt"},
					},
				})
			case "/dl/" + assetName:
				_, _ = w.Write(archiveBytes)
			case "/dl/checksums.txt":
				_, _ = w.Write([]byte(checksums))
			}
		}))
		defer srv.Close()

		u := &updater.Updater{
			Config:         backupconfig.UpdateConfig{Enabled: true, GitHubRepo: "shadowbane/mysql-dumper-go", APIBaseURL: srv.URL},
			CurrentVersion: "v2.3.0",
			BasePath:       baseDir,
			ExecPath:       execPath,
			GOOS:           "linux",
			GOARCH:         "amd64",
			HTTPClient:     srv.Client(),
		}

		if _, err := u.Apply(context.Background()); err == nil || !strings.Contains(err.Error(), "unsafe archive path") {
			t.Fatalf("expected unsafe archive path error, got %v", err)
		}
	})

	t.Run("GitHub 404 returns clean status without error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.NotFound(w, nil)
		}))
		defer srv.Close()

		u := &updater.Updater{
			Config:         backupconfig.UpdateConfig{Enabled: true, GitHubRepo: "shadowbane/mysql-dumper-go", APIBaseURL: srv.URL},
			CurrentVersion: "v2.3.0",
			BasePath:       t.TempDir(),
			ExecPath:       filepath.Join(t.TempDir(), "mysql-dumper-go"),
			HTTPClient:     srv.Client(),
		}

		st, err := u.Check(context.Background(), true)
		if err != nil {
			t.Fatalf("expected nil error on 404, got %v", err)
		}
		if st.CanSelfUpdate || st.UpdateAvailable || st.UnsupportedReason != "No GitHub Releases published yet." {
			t.Fatalf("unexpected status on 404: %+v", st)
		}
	})
}

func TestUpdaterCheckReturnsRecentReleases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/shadowbane/mysql-dumper-go/releases" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"tag_name":     "v2.6.0-draft",
					"draft":        true,
					"prerelease":   false,
					"html_url":     "https://github.com/shadowbane/mysql-dumper-go/releases/tag/v2.6.0-draft",
					"body":         "Draft notes",
					"published_at": "2026-12-30T00:00:00Z",
				},
				{
					"tag_name":     "v2.6.0-rc1",
					"draft":        false,
					"prerelease":   true,
					"html_url":     "https://github.com/shadowbane/mysql-dumper-go/releases/tag/v2.6.0-rc1",
					"body":         "RC notes",
					"published_at": "2026-12-29T18:00:00Z",
				},
				{
					"tag_name":     "v2.5.1",
					"draft":        false,
					"prerelease":   false,
					"html_url":     "https://github.com/shadowbane/mysql-dumper-go/releases/tag/v2.5.1",
					"body":         "### Fixed\n- Overlayfs fix",
					"published_at": "2026-12-29T12:44:47Z",
				},
				{
					"tag_name":     "v2.5.0",
					"draft":        false,
					"prerelease":   false,
					"html_url":     "https://github.com/shadowbane/mysql-dumper-go/releases/tag/v2.5.0",
					"body":         "### Added\n- Audit logs",
					"published_at": "2026-12-29T12:00:00Z",
				},
				{
					"tag_name":     "v2.4.0",
					"draft":        false,
					"prerelease":   false,
					"html_url":     "https://github.com/shadowbane/mysql-dumper-go/releases/tag/v2.4.0",
					"body":         "**Full Changelog**: https://github.com/shadowbane/mysql-dumper-go/compare/v2.3.0...v2.4.0",
					"published_at": "2026-12-29T11:00:00Z",
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	u := &updater.Updater{
		Config: backupconfig.UpdateConfig{
			Enabled:    true,
			GitHubRepo: "shadowbane/mysql-dumper-go",
			APIBaseURL: srv.URL,
		},
		CurrentVersion: "v2.5.0",
		BasePath:       t.TempDir(),
		ExecPath:       filepath.Join(t.TempDir(), "mysql-dumper-go"),
		HTTPClient:     srv.Client(),
	}

	st, err := u.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if st.LatestVersion != "v2.5.1" {
		t.Fatalf("expected LatestVersion v2.5.1, got %q", st.LatestVersion)
	}
	if st.ReleaseNotes != "### Fixed\n- Overlayfs fix" {
		t.Fatalf("unexpected ReleaseNotes: %q", st.ReleaseNotes)
	}
	if len(st.Releases) != 3 {
		t.Fatalf("expected 3 published releases, got %d: %+v", len(st.Releases), st.Releases)
	}
	wantVersions := []string{"v2.5.1", "v2.5.0", "v2.4.0"}
	for i, want := range wantVersions {
		got := st.Releases[i]
		if got.Version != want || got.URL == "" || got.Notes == "" || got.PublishedAt == "" {
			t.Fatalf("release[%d] = %+v, want version %q with URL, Notes, PublishedAt", i, got, want)
		}
	}
}

func TestOrderSupervisorPrograms(t *testing.T) {
	statusSample := `
mysql-dumper-scheduler           RUNNING   pid 30, uptime 0:10:00
mysql-dumper-web                 RUNNING   pid 10, uptime 0:10:00
mysql-dumper-worker-backups_00   RUNNING   pid 25, uptime 0:10:00
mysql-dumper-worker-mail_00      RUNNING   pid 20, uptime 0:10:00
nginx                            RUNNING   pid 40, uptime 0:10:00
`

	t.Run("docker container orders web first, scheduler next, and backups last", func(t *testing.T) {
		selfFound, targets := updater.OrderSupervisorPrograms(statusSample, 10, true)
		if !selfFound {
			t.Fatal("expected selfFound to be true")
		}
		want := []string{
			"mysql-dumper-web",
			"mysql-dumper-scheduler",
			"mysql-dumper-worker-mail_00",
			"nginx",
			"mysql-dumper-worker-backups_00",
		}
		if !slices.Equal(targets, want) {
			t.Fatalf("targets = %v, want %v", targets, want)
		}
	})

	t.Run("bare-metal shared supervisor filters unrelated programs", func(t *testing.T) {
		selfFound, targets := updater.OrderSupervisorPrograms(statusSample, 10, false)
		if !selfFound {
			t.Fatal("expected selfFound to be true")
		}
		want := []string{
			"mysql-dumper-web",
			"mysql-dumper-scheduler",
			"mysql-dumper-worker-mail_00",
			"mysql-dumper-worker-backups_00",
		}
		if !slices.Equal(targets, want) {
			t.Fatalf("targets = %v, want %v", targets, want)
		}
	})

	t.Run("standalone process not in status returns selfFound=false", func(t *testing.T) {
		selfFound, targets := updater.OrderSupervisorPrograms("nginx RUNNING pid 40, uptime 0:10:00\n", 9999, false)
		if selfFound {
			t.Fatal("expected selfFound to be false")
		}
		if len(targets) != 0 {
			t.Fatalf("expected 0 targets, got %v", targets)
		}
	})
}

func TestStartDetachedSupervisorRestarts(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")
	fakeSup := filepath.Join(dir, "supervisorctl")

	var healthChecks atomic.Int32
	healthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := healthChecks.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer healthSrv.Close()

	script := fmt.Sprintf("#!/bin/sh\necho \"noisy stdout\"\necho \"noisy stderr\" >&2\necho \"$*\" >> %q\n", logPath)
	if err := os.WriteFile(fakeSup, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	targets := []string{
		"mysql-dumper-web",
		"mysql-dumper-scheduler",
		"mysql-dumper-worker-mail_00",
		"mysql-dumper-worker-backups_00",
	}
	if err := updater.StartDetachedSupervisorRestarts(fakeSup, healthSrv.URL, targets); err != nil {
		t.Fatalf("StartDetachedSupervisorRestarts failed: %v", err)
	}

	want := "restart mysql-dumper-web\nrestart mysql-dumper-scheduler\nrestart mysql-dumper-worker-mail_00\nrestart mysql-dumper-worker-backups_00\n"
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(logPath)
		if err == nil && string(data) == want {
			if healthChecks.Load() < 3 {
				t.Fatalf("expected at least 3 health checks before subsequent restarts, got %d", healthChecks.Load())
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	got, _ := os.ReadFile(logPath)
	t.Fatalf("expected log %q, got %q (healthChecks=%d)", want, string(got), healthChecks.Load())
}

func TestUpdaterStandaloneSetsManualWorkerRestartWarning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/shadowbane/mysql-dumper-go/releases/latest" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v2.5.3",
				"html_url": "https://github.com/shadowbane/mysql-dumper-go/releases/tag/v2.5.3",
				"body":     "### Fixed\n- Rolling restart",
				"assets":   []map[string]any{},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	standaloneUpdater := &updater.Updater{
		Config:                 backupconfig.UpdateConfig{Enabled: true, GitHubRepo: "shadowbane/mysql-dumper-go", APIBaseURL: srv.URL},
		CurrentVersion:         "v2.5.2",
		BasePath:               t.TempDir(),
		ExecPath:               filepath.Join(t.TempDir(), "mysql-dumper-go"),
		ProcessManagerOverride: updater.ProcessManagerStandalone,
		HTTPClient:             srv.Client(),
	}
	st, err := standaloneUpdater.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if st.ProcessManager != updater.ProcessManagerStandalone || !st.ManualWorkerRestartRequired || st.RestartNotice == "" {
		t.Fatalf("expected standalone warning fields, got %+v", st)
	}

	for _, pm := range []string{updater.ProcessManagerSupervisor, updater.ProcessManagerSystemd} {
		managedUpdater := &updater.Updater{
			Config:                 backupconfig.UpdateConfig{Enabled: true, GitHubRepo: "shadowbane/mysql-dumper-go", APIBaseURL: srv.URL},
			CurrentVersion:         "v2.5.2",
			BasePath:               t.TempDir(),
			ExecPath:               filepath.Join(t.TempDir(), "mysql-dumper-go"),
			ProcessManagerOverride: pm,
			HTTPClient:             srv.Client(),
		}
		managedSt, err := managedUpdater.Check(context.Background(), true)
		if err != nil {
			t.Fatalf("Check(%s) failed: %v", pm, err)
		}
		if managedSt.ProcessManager != pm || managedSt.ManualWorkerRestartRequired || managedSt.RestartNotice != "" {
			t.Fatalf("expected no manual restart warning for %s, got %+v", pm, managedSt)
		}
	}
}

func TestStandaloneRestartUsesExecFunc(t *testing.T) {
	baseDir := t.TempDir()
	execPath := filepath.Join(baseDir, "mysql-dumper-go")
	if err := os.WriteFile(execPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	assetName := "mysql-dumper-go_v2.4.0_linux_amd64.tar.gz"
	archiveBytes := makeTarGz(t, map[string]string{
		"mysql-dumper-go": "new-binary",
	})
	sum := sha256.Sum256(archiveBytes)
	checksumsBody := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/shadowbane/mysql-dumper-go/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v2.4.0",
				"assets": []map[string]any{
					{"name": assetName, "size": len(archiveBytes), "browser_download_url": srv.URL + "/dl/" + assetName},
					{"name": "checksums.txt", "size": len(checksumsBody), "browser_download_url": srv.URL + "/dl/checksums.txt"},
				},
			})
		case "/dl/" + assetName:
			_, _ = w.Write(archiveBytes)
		case "/dl/checksums.txt":
			_, _ = w.Write([]byte(checksumsBody))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	var called atomic.Bool
	var gotArgv0 string
	var gotArgs []string
	u := &updater.Updater{
		Config: backupconfig.UpdateConfig{
			Enabled:    true,
			GitHubRepo: "shadowbane/mysql-dumper-go",
			APIBaseURL: srv.URL,
		},
		CurrentVersion: "v2.3.0",
		BasePath:       baseDir,
		ExecPath:       execPath,
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
		ExecFunc: func(argv0 string, argv, _ []string) error {
			gotArgv0 = argv0
			gotArgs = slices.Clone(argv)
			called.Store(true)
			return nil
		},
		RunBinaryCmd: func(_ context.Context, _ string, _ ...string) ([]byte, error) {
			return []byte("ok"), nil
		},
	}

	if _, err := u.Apply(context.Background()); err != nil {
		t.Fatalf("Apply failed: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if called.Load() {
			if gotArgv0 != execPath {
				t.Fatalf("ExecFunc argv0 = %q, want %q", gotArgv0, execPath)
			}
			if len(gotArgs) == 0 || gotArgs[0] != execPath {
				t.Fatalf("ExecFunc argv = %v, want first element %q", gotArgs, execPath)
			}
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("timed out waiting for standalone ExecFunc to be called")
}
