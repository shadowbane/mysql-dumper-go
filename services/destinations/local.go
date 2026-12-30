package destinations

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/models"
)

type LocalDestination struct {
	disk    string
	path    string
	root    string
	baseDir string
}

func NewLocal(disk, basePath string) *LocalDestination {
	return &LocalDestination{disk: disk, path: basePath}
}

func NewLocalWithRoot(disk, basePath, root, baseDir string) *LocalDestination {
	return &LocalDestination{
		disk:    disk,
		path:    basePath,
		root:    strings.TrimSpace(root),
		baseDir: baseDir,
	}
}

func (l *LocalDestination) resolveDisk(ctx context.Context) (*storage.Disk, error) {
	if l.root != "" {
		return storage.New(config.Filesystems{
			Default: l.disk,
			Disks: map[string]config.Disk{
				l.disk: config.LocalDisk{Root: l.root},
			},
		}, l.baseDir, slog.Default())
	}
	return storage.From(ctx).Disk(l.disk), nil
}

func (l *LocalDestination) TestConnection(ctx context.Context) error {
	disk, err := l.resolveDisk(ctx)
	if err != nil {
		return err
	}
	dir := strings.Trim(strings.TrimSpace(l.path), "/")
	if dir != "" {
		if err := disk.MakeDirectory(ctx, dir); err != nil {
			return fmt.Errorf("local directory %q not writable: %w", dir, err)
		}
	}
	return nil
}

func (l *LocalDestination) ID() string   { return "local_" + l.disk }
func (l *LocalDestination) Disk() string { return l.disk }

func (l *LocalDestination) Store(ctx context.Context, backupLogID, tempFilePath, filename string) (string, error) {
	finalPath := joinRemotePath(l.path, filename)
	disk, err := l.resolveDisk(ctx)
	if err != nil {
		return "", fmt.Errorf("%s destination failed: %w", l.disk, err)
	}

	hash, expectedSize, err := computeFileMD5(tempFilePath)
	if err != nil {
		return "", fmt.Errorf("%s destination failed: %w", l.disk, err)
	}

	f, err := os.Open(tempFilePath)
	if err != nil {
		return "", fmt.Errorf("%s destination failed: open temp file: %w", l.disk, err)
	}
	defer f.Close()

	if err := disk.WriteStream(ctx, finalPath, f); err != nil {
		_ = disk.Delete(ctx, finalPath)
		return "", fmt.Errorf("%s destination failed: %w", l.disk, err)
	}

	storedSize, err := disk.Size(ctx, finalPath)
	if err != nil {
		_ = disk.Delete(ctx, finalPath)
		return "", fmt.Errorf("%s destination failed: verify size: %w", l.disk, err)
	}
	if storedSize != expectedSize {
		_ = disk.Delete(ctx, finalPath)
		return "", fmt.Errorf("%s destination failed: stored file size mismatch (expected %d bytes, got %d)", l.disk, expectedSize, storedSize)
	}

	if _, err := createFileRecord(ctx, backupLogID, l.ID(), l.disk, filename, finalPath, expectedSize, hash); err != nil {
		return "", fmt.Errorf("%s destination failed: %w", l.disk, err)
	}
	return finalPath, nil
}

func (l *LocalDestination) DeleteFile(ctx context.Context, file *models.File) error {
	disk, err := l.resolveDisk(ctx)
	if err != nil {
		return err
	}
	if exists, err := disk.Exists(ctx, file.Path); err == nil && exists {
		if err := disk.Delete(ctx, file.Path); err != nil {
			return err
		}
	}
	return softDeleteFileRecord(ctx, file)
}

func (l *LocalDestination) StorageCapacity(_ context.Context) (*models.DestinationStorageCapacity, error) {
	base := strings.TrimSpace(l.root)
	if base == "" {
		if l.baseDir != "" {
			base = filepath.Join(l.baseDir, "storage", "app", "private")
		} else {
			base = filepath.Join("storage", "app", "private")
		}
	} else if !filepath.IsAbs(base) && l.baseDir != "" {
		base = filepath.Join(l.baseDir, base)
	}

	target := base
	if sub := strings.Trim(strings.TrimSpace(l.path), "/"); sub != "" {
		target = filepath.Join(base, filepath.FromSlash(sub))
	}

	probe := target
	for {
		if info, err := os.Stat(probe); err == nil && info.IsDir() {
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}

	total, avail, err := localDiskCapacity(probe)
	if err != nil {
		return nil, fmt.Errorf("stat local disk %q: %w", probe, err)
	}
	return models.NewDestinationStorageCapacity(total, avail), nil
}

func (l *LocalDestination) Download(_ context.Context, _ *models.File) *web.Response {
	return web.Abort(http.StatusForbidden)
}
