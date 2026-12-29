package updater

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"app/services/backupconfig"
)

const (
	cacheTTL       = 5 * time.Minute
	maxArchiveSize = 512 << 20 // 512 MiB safety cap
)

var (
	errNoReleasesPublished = errors.New("no releases published")
	renamePath             = os.Rename
)

type ReleaseEntry struct {
	Version     string `json:"version"`
	URL         string `json:"url,omitempty"`
	Notes       string `json:"notes,omitempty"`
	PublishedAt string `json:"published_at,omitempty"`
}

type Status struct {
	Enabled           bool           `json:"enabled"`
	CurrentVersion    string         `json:"current_version"`
	LatestVersion     string         `json:"latest_version"`
	UpdateAvailable   bool           `json:"update_available"`
	IsDev             bool           `json:"is_dev"`
	CanSelfUpdate     bool           `json:"can_self_update"`
	UnsupportedReason string         `json:"unsupported_reason,omitempty"`
	ReleaseURL        string         `json:"release_url,omitempty"`
	ReleaseNotes      string         `json:"release_notes,omitempty"`
	PublishedAt       string         `json:"published_at,omitempty"`
	Releases          []ReleaseEntry `json:"releases,omitempty"`
	AssetName         string         `json:"asset_name,omitempty"`
	AssetSize         int64          `json:"asset_size,omitempty"`
	CheckedAt         string         `json:"checked_at"`
}

type ApplyResult struct {
	FromVersion     string `json:"from_version"`
	ToVersion       string `json:"to_version"`
	Restarting      bool   `json:"restarting"`
	MigrationOutput string `json:"migration_output,omitempty"`
}

type Updater struct {
	Config         backupconfig.UpdateConfig
	CurrentVersion string
	BasePath       string
	ExecPath       string
	GOOS           string
	GOARCH         string
	HTTPClient     *http.Client
	RestartFunc    func()
	RunBinaryCmd   func(ctx context.Context, bin string, args ...string) ([]byte, error)

	applying     sync.Mutex
	cacheMu      sync.RWMutex
	cachedStatus *Status
	cachedAt     time.Time
	archiveURL   string
	checksumsURL string
}

func New(cfg backupconfig.UpdateConfig, basePath, currentVersion string) *Updater {
	execPath, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(execPath); err == nil && resolved != "" {
		execPath = resolved
	}
	return &Updater{
		Config:         cfg,
		CurrentVersion: strings.TrimSpace(currentVersion),
		BasePath:       basePath,
		ExecPath:       execPath,
		GOOS:           runtime.GOOS,
		GOARCH:         runtime.GOARCH,
		HTTPClient:     &http.Client{Timeout: 2 * time.Minute},
		RestartFunc:    defaultRestart,
		RunBinaryCmd: func(ctx context.Context, bin string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, bin, args...).CombinedOutput()
		},
	}
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	Body        string    `json:"body"`
	PublishedAt string    `json:"published_at"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	Assets      []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// Check queries GitHub Releases for the latest release, caching the response
// for 5 minutes unless forceRefresh is true.
func (u *Updater) Check(ctx context.Context, forceRefresh bool) (*Status, error) {
	if !forceRefresh {
		u.cacheMu.RLock()
		if u.cachedStatus != nil && time.Since(u.cachedAt) < cacheTTL {
			cp := *u.cachedStatus
			cp.Releases = slices.Clone(u.cachedStatus.Releases)
			u.cacheMu.RUnlock()
			return &cp, nil
		}
		u.cacheMu.RUnlock()
	}

	cur := strings.TrimSpace(u.CurrentVersion)
	if cur == "" {
		cur = "dev"
	}
	isDev := strings.EqualFold(cur, "dev")

	status := &Status{
		Enabled:        u.Config.Enabled,
		CurrentVersion: cur,
		IsDev:          isDev,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}

	if !u.Config.Enabled {
		status.UnsupportedReason = "Self-update is disabled via UPDATE_ENABLED=false."
		return status, nil
	}

	var rel *ghRelease
	var releaseEntries []ReleaseEntry

	if recent, recentErr := u.fetchRecentReleases(ctx, 10); recentErr == nil {
		if len(recent) == 0 {
			status.CanSelfUpdate = false
			status.UnsupportedReason = "No GitHub Releases published yet."
			u.cacheMu.Lock()
			cp := *status
			cp.Releases = slices.Clone(status.Releases)
			u.cachedStatus = &cp
			u.cachedAt = time.Now()
			u.cacheMu.Unlock()
			return status, nil
		}

		bestIdx := 0
		for i := 1; i < len(recent); i++ {
			if CompareSemver(recent[bestIdx].TagName, recent[i].TagName) < 0 {
				bestIdx = i
			}
		}
		picked := recent[bestIdx]
		rel = &picked

		limit := min(len(recent), 10)
		releaseEntries = make([]ReleaseEntry, 0, limit)
		for i := range limit {
			r := recent[i]
			releaseEntries = append(releaseEntries, ReleaseEntry{
				Version:     strings.TrimSpace(r.TagName),
				URL:         r.HTMLURL,
				Notes:       r.Body,
				PublishedAt: r.PublishedAt,
			})
		}
	} else {
		var err error
		rel, err = u.fetchLatestRelease(ctx)
		if err != nil {
			if errors.Is(err, errNoReleasesPublished) {
				status.CanSelfUpdate = false
				status.UnsupportedReason = "No GitHub Releases published yet."
				u.cacheMu.Lock()
				cp := *status
				cp.Releases = slices.Clone(status.Releases)
				u.cachedStatus = &cp
				u.cachedAt = time.Now()
				u.cacheMu.Unlock()
				return status, nil
			}
			return nil, err
		}
		releaseEntries = []ReleaseEntry{
			{
				Version:     strings.TrimSpace(rel.TagName),
				URL:         rel.HTMLURL,
				Notes:       rel.Body,
				PublishedAt: rel.PublishedAt,
			},
		}
	}

	status.LatestVersion = strings.TrimSpace(rel.TagName)
	status.ReleaseURL = rel.HTMLURL
	status.ReleaseNotes = rel.Body
	status.PublishedAt = rel.PublishedAt
	status.Releases = releaseEntries
	status.UpdateAvailable = CompareSemver(cur, status.LatestVersion) < 0

	expectedAsset := fmt.Sprintf("mysql-dumper-go_%s_%s_%s.tar.gz", status.LatestVersion, u.goos(), u.goarch())
	var archiveAsset, checksumAsset *ghAsset
	for i := range rel.Assets {
		switch rel.Assets[i].Name {
		case expectedAsset:
			archiveAsset = &rel.Assets[i]
		case "checksums.txt":
			checksumAsset = &rel.Assets[i]
		}
	}
	if archiveAsset != nil {
		status.AssetName = archiveAsset.Name
		status.AssetSize = archiveAsset.Size
		u.archiveURL = archiveAsset.BrowserDownloadURL
	} else {
		u.archiveURL = ""
	}
	if checksumAsset != nil {
		u.checksumsURL = checksumAsset.BrowserDownloadURL
	} else {
		u.checksumsURL = ""
	}

	switch {
	case isDev:
		status.CanSelfUpdate = false
		status.UnsupportedReason = "Self-update is disabled for local dev builds."
	case archiveAsset == nil || checksumAsset == nil:
		status.CanSelfUpdate = false
		status.UnsupportedReason = fmt.Sprintf("No release bundle found for %s/%s.", u.goos(), u.goarch())
	case !u.isExecDirWritable():
		status.CanSelfUpdate = false
		status.UnsupportedReason = "Executable directory is not writable."
	default:
		status.CanSelfUpdate = true
	}

	u.cacheMu.Lock()
	cp := *status
	cp.Releases = slices.Clone(status.Releases)
	u.cachedStatus = &cp
	u.cachedAt = time.Now()
	u.cacheMu.Unlock()
	return status, nil
}

// Apply downloads the latest release bundle, verifies its SHA-256 checksum,
// validates and runs database migrations with the new binary, atomically swaps
// the binary and public/build assets, and schedules a process/Supervisor restart.
func (u *Updater) Apply(ctx context.Context) (*ApplyResult, error) {
	if !u.applying.TryLock() {
		return nil, errors.New("an update is already in progress")
	}
	defer u.applying.Unlock()

	status, err := u.Check(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("check latest release: %w", err)
	}
	if !status.CanSelfUpdate {
		return nil, errors.New(status.UnsupportedReason)
	}
	if !status.UpdateAvailable {
		return nil, fmt.Errorf("already running the latest version (%s)", status.CurrentVersion)
	}
	if u.archiveURL == "" || u.checksumsURL == "" {
		return nil, errors.New("release archive or checksums.txt URL missing")
	}

	expectedSHA, err := u.fetchExpectedSHA256(ctx, u.checksumsURL, status.AssetName)
	if err != nil {
		return nil, fmt.Errorf("fetch checksums: %w", err)
	}

	execPath := u.execPath()
	execDir := filepath.Dir(execPath)
	tmpDir, err := os.MkdirTemp(execDir, ".self-update-*")
	if err != nil {
		return nil, fmt.Errorf("create staging directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	archivePath := filepath.Join(tmpDir, status.AssetName)
	actualSHA, err := u.downloadAndHash(ctx, u.archiveURL, archivePath)
	if err != nil {
		return nil, fmt.Errorf("download release archive: %w", err)
	}
	if !strings.EqualFold(actualSHA, expectedSHA) {
		return nil, fmt.Errorf("checksum mismatch for %s: got %s, want %s", status.AssetName, actualSHA, expectedSHA)
	}

	extractDir := filepath.Join(tmpDir, "extracted")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return nil, err
	}
	if err := extractTarGzSafe(archivePath, extractDir); err != nil {
		return nil, fmt.Errorf("extract release archive: %w", err)
	}

	newBin := filepath.Join(extractDir, "mysql-dumper-go")
	if info, err := os.Stat(newBin); err != nil || info.IsDir() {
		return nil, errors.New("release archive missing mysql-dumper-go binary")
	}
	if err := os.Chmod(newBin, 0o755); err != nil {
		return nil, fmt.Errorf("chmod new binary: %w", err)
	}

	runCmd := u.RunBinaryCmd
	if runCmd == nil {
		runCmd = func(ctx context.Context, bin string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, bin, args...).CombinedOutput()
		}
	}

	if out, err := runCmd(ctx, newBin, "list"); err != nil {
		return nil, fmt.Errorf("new binary smoke test failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	migOut, err := runCmd(ctx, newBin, "migrate", "--force", "--seed")
	if err != nil {
		return nil, fmt.Errorf("database migration failed: %w (%s)", err, strings.TrimSpace(string(migOut)))
	}

	// Atomically swap public/build if bundled in the release archive.
	newBuildDir := filepath.Join(extractDir, "public", "build")
	if info, err := os.Stat(newBuildDir); err == nil && info.IsDir() {
		if err := swapBuildDir(filepath.Join(u.basePath(), "public"), newBuildDir); err != nil {
			return nil, fmt.Errorf("swap frontend assets: %w", err)
		}
	}

	// Backup current binary and atomically replace it.
	bakPath := execPath + ".bak"
	_ = copyFile(execPath, bakPath, 0o755)
	if err := renamePath(newBin, execPath); err != nil {
		if !errors.Is(err, syscall.EXDEV) {
			return nil, fmt.Errorf("replace executable: %w", err)
		}
		_ = os.Remove(execPath)
		if copyErr := copyFile(newBin, execPath, 0o755); copyErr != nil {
			_ = copyFile(bakPath, execPath, 0o755)
			return nil, fmt.Errorf("replace executable: %w", copyErr)
		}
	}

	u.cacheMu.Lock()
	u.cachedStatus = nil
	u.cachedAt = time.Time{}
	u.cacheMu.Unlock()

	restart := u.RestartFunc
	if restart == nil {
		restart = defaultRestart
	}
	time.AfterFunc(1200*time.Millisecond, restart)

	return &ApplyResult{
		FromVersion:     status.CurrentVersion,
		ToVersion:       status.LatestVersion,
		Restarting:      true,
		MigrationOutput: strings.TrimSpace(string(migOut)),
	}, nil
}

func (u *Updater) fetchLatestRelease(ctx context.Context) (*ghRelease, error) {
	base := strings.TrimRight(strings.TrimSpace(u.Config.APIBaseURL), "/")
	if base == "" {
		base = "https://api.github.com"
	}
	repo := strings.Trim(strings.TrimSpace(u.Config.GitHubRepo), "/")
	if repo == "" {
		repo = "shadowbane/mysql-dumper-go"
	}

	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", base, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "mysql-dumper-go/"+u.CurrentVersion)
	if tok := strings.TrimSpace(u.Config.GitHubToken); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := u.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, errNoReleasesPublished
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("GitHub API returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decode GitHub release response: %w", err)
	}
	return &rel, nil
}

func (u *Updater) fetchRecentReleases(ctx context.Context, limit int) ([]ghRelease, error) {
	base := strings.TrimRight(strings.TrimSpace(u.Config.APIBaseURL), "/")
	if base == "" {
		base = "https://api.github.com"
	}
	repo := strings.Trim(strings.TrimSpace(u.Config.GitHubRepo), "/")
	if repo == "" {
		repo = "shadowbane/mysql-dumper-go"
	}

	endpoint := fmt.Sprintf("%s/repos/%s/releases?per_page=%d", base, repo, limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "mysql-dumper-go/"+u.CurrentVersion)
	if tok := strings.TrimSpace(u.Config.GitHubToken); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := u.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	var raw []ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode GitHub releases response: %w", err)
	}

	published := make([]ghRelease, 0, len(raw))
	for _, r := range raw {
		if r.Draft || r.Prerelease || strings.TrimSpace(r.TagName) == "" {
			continue
		}
		published = append(published, r)
	}
	return published, nil
}

func (u *Updater) fetchExpectedSHA256(ctx context.Context, rawURL, assetName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "mysql-dumper-go/"+u.CurrentVersion)
	if tok := strings.TrimSpace(u.Config.GitHubToken); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := u.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksums download returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}

	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			name := strings.TrimPrefix(fields[1], "*")
			if name == assetName || filepath.Base(name) == assetName {
				return strings.ToLower(fields[0]), nil
			}
		}
	}
	return "", fmt.Errorf("no checksum entry found for %s", assetName)
}

func (u *Updater) downloadAndHash(ctx context.Context, rawURL, dstPath string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "mysql-dumper-go/"+u.CurrentVersion)
	if tok := strings.TrimSpace(u.Config.GitHubToken); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := u.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("archive download returned HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, maxArchiveSize+1)
	written, err := io.Copy(io.MultiWriter(f, hasher), limited)
	if err != nil {
		return "", err
	}
	if written > maxArchiveSize {
		return "", errors.New("release archive exceeds maximum allowed size")
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func extractTarGzSafe(archivePath, dstDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	cleanBase := filepath.Clean(dstDir) + string(os.PathSeparator)

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}

		cleanName := filepath.Clean(strings.TrimPrefix(hdr.Name, "./"))
		if cleanName == "." || cleanName == "" {
			continue
		}
		if filepath.IsAbs(cleanName) || strings.HasPrefix(cleanName, "..") {
			return fmt.Errorf("unsafe archive path %q", hdr.Name)
		}
		target := filepath.Join(dstDir, cleanName)
		if !strings.HasPrefix(target, cleanBase) {
			return fmt.Errorf("archive path escapes target directory: %q", hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, io.LimitReader(tr, maxArchiveSize)); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink, tar.TypeLink:
			return fmt.Errorf("symlinks/hardlinks are not permitted in release archive (%q)", hdr.Name)
		}
	}
	return nil
}

func moveDir(src, dst string) error {
	if err := renamePath(src, dst); err == nil {
		return nil
	}
	if err := copyDir(src, dst); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

func swapBuildDir(publicDir, newBuildSrc string) error {
	if err := os.MkdirAll(publicDir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(publicDir, "build")
	staged := filepath.Join(publicDir, ".build.new")
	backup := filepath.Join(publicDir, ".build.old")

	_ = os.RemoveAll(staged)
	_ = os.RemoveAll(backup)

	if err := moveDir(newBuildSrc, staged); err != nil {
		return err
	}

	hadExisting := false
	if _, err := os.Stat(dst); err == nil {
		hadExisting = true
		if err := moveDir(dst, backup); err != nil {
			_ = os.RemoveAll(staged)
			return err
		}
	}

	if err := moveDir(staged, dst); err != nil {
		if hadExisting {
			_ = moveDir(backup, dst)
		}
		_ = os.RemoveAll(staged)
		return err
	}

	if hadExisting {
		_ = os.RemoveAll(backup)
	}
	return nil
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return copyFile(path, target, info.Mode()&0o777)
	})
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func defaultRestart() {
	if supPath, err := exec.LookPath("supervisorctl"); err == nil {
		if err := exec.Command(supPath, "status").Run(); err == nil {
			if out, err := exec.Command(supPath, "restart", "all").CombinedOutput(); err == nil {
				slog.Info("supervisorctl restart all succeeded", "output", strings.TrimSpace(string(out)))
				return
			} else {
				slog.Warn("supervisorctl restart all failed, falling back to SIGTERM", "error", err, "output", strings.TrimSpace(string(out)))
			}
		}
	}
	_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
}

func (u *Updater) httpClient() *http.Client {
	if u.HTTPClient != nil {
		return u.HTTPClient
	}
	return http.DefaultClient
}

func (u *Updater) execPath() string {
	if u.ExecPath != "" {
		return u.ExecPath
	}
	p, _ := os.Executable()
	return p
}

func (u *Updater) basePath() string {
	if u.BasePath != "" {
		return u.BasePath
	}
	return "."
}

func (u *Updater) goos() string {
	if u.GOOS != "" {
		return u.GOOS
	}
	return runtime.GOOS
}

func (u *Updater) goarch() string {
	if u.GOARCH != "" {
		return u.GOARCH
	}
	return runtime.GOARCH
}

func (u *Updater) isExecDirWritable() bool {
	p := u.execPath()
	if p == "" {
		return false
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".write-check-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// CompareSemver compares two version strings (e.g. "v2.3.0" vs "v2.4.0").
// Returns -1 if a < b, 0 if equal, 1 if a > b. "dev" is always < any semver.
func CompareSemver(a, b string) int {
	aNorm := strings.TrimSpace(strings.TrimPrefix(a, "v"))
	bNorm := strings.TrimSpace(strings.TrimPrefix(b, "v"))
	if aNorm == bNorm {
		return 0
	}
	if aNorm == "" || strings.EqualFold(aNorm, "dev") {
		return -1
	}
	if bNorm == "" || strings.EqualFold(bNorm, "dev") {
		return 1
	}

	aCore, aPre, _ := strings.Cut(aNorm, "-")
	bCore, bPre, _ := strings.Cut(bNorm, "-")

	aParts := parseSemverParts(aCore)
	bParts := parseSemverParts(bCore)
	for i := 0; i < 3; i++ {
		if aParts[i] < bParts[i] {
			return -1
		}
		if aParts[i] > bParts[i] {
			return 1
		}
	}

	if aPre == bPre {
		return 0
	}
	if aPre == "" {
		return 1
	}
	if bPre == "" {
		return -1
	}
	return strings.Compare(aPre, bPre)
}

func parseSemverParts(core string) [3]int {
	var out [3]int
	segs := strings.Split(core, ".")
	for i := 0; i < 3 && i < len(segs); i++ {
		if n, err := strconv.Atoi(segs[i]); err == nil {
			out[i] = n
		}
	}
	return out
}
