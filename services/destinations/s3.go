package destinations

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/models"
)

type S3Destination struct {
	disk    string
	path    string
	s3Cfg   *config.S3Disk
	baseDir string
}

func NewS3(disk, basePath string) *S3Destination {
	return &S3Destination{disk: disk, path: basePath}
}

// NewS3WithConfig constructs an S3Destination backed by dynamic runtime credentials
// (from the backup_destinations table) instead of the boot-time .env disk.
func NewS3WithConfig(disk, basePath string, s3Cfg config.S3Disk, baseDir string) *S3Destination {
	cfgCopy := s3Cfg
	return &S3Destination{
		disk:    disk,
		path:    basePath,
		s3Cfg:   &cfgCopy,
		baseDir: baseDir,
	}
}

func (s *S3Destination) resolveDisk(ctx context.Context) (*storage.Disk, error) {
	if s.s3Cfg != nil {
		return storage.New(config.Filesystems{
			Default: s.disk,
			Disks: map[string]config.Disk{
				s.disk: *s.s3Cfg,
			},
		}, s.baseDir, slog.Default())
	}
	return storage.From(ctx).Disk(s.disk), nil
}

func (s *S3Destination) TestConnection(ctx context.Context) error {
	disk, err := s.resolveDisk(ctx)
	if err != nil {
		return err
	}
	// Read-only probe: checking existence of a nonexistent probe key verifies
	// credentials, bucket reachability, and region signing without mutating S3.
	probe := joinRemotePath(s.path, ".mysql-dumper-connection-probe")
	if _, err := disk.Exists(ctx, probe); err != nil {
		return fmt.Errorf("s3 connection check failed: %w", err)
	}
	return nil
}

func (s *S3Destination) ID() string   { return "s3_" + s.disk }
func (s *S3Destination) Disk() string { return s.disk }

func (s *S3Destination) Store(ctx context.Context, backupLogID, tempFilePath, filename string) (string, error) {
	finalPath := joinRemotePath(s.path, filename)
	disk, err := s.resolveDisk(ctx)
	if err != nil {
		return "", fmt.Errorf("%s destination failed: %w", s.disk, err)
	}

	hash, expectedSize, err := computeFileMD5(tempFilePath)
	if err != nil {
		return "", fmt.Errorf("%s destination failed: %w", s.disk, err)
	}

	f, err := os.Open(tempFilePath)
	if err != nil {
		return "", fmt.Errorf("%s destination failed: open temp file: %w", s.disk, err)
	}
	defer f.Close()

	if err := disk.WriteStream(ctx, finalPath, f); err != nil {
		_ = disk.Delete(ctx, finalPath)
		return "", fmt.Errorf("%s destination failed: %w", s.disk, err)
	}

	storedSize, err := disk.Size(ctx, finalPath)
	if err != nil {
		_ = disk.Delete(ctx, finalPath)
		return "", fmt.Errorf("%s destination failed: verify size: %w", s.disk, err)
	}
	if storedSize != expectedSize {
		_ = disk.Delete(ctx, finalPath)
		return "", fmt.Errorf("%s destination failed: stored file size mismatch (expected %d bytes, got %d)", s.disk, expectedSize, storedSize)
	}

	if _, err := createFileRecord(ctx, backupLogID, s.ID(), s.disk, filename, finalPath, expectedSize, hash); err != nil {
		_ = disk.Delete(ctx, finalPath)
		return "", fmt.Errorf("%s destination failed: %w", s.disk, err)
	}
	return finalPath, nil
}

func (s *S3Destination) DeleteFile(ctx context.Context, file *models.File) error {
	disk, err := s.resolveDisk(ctx)
	if err != nil {
		return err
	}
	exists, err := disk.Exists(ctx, file.Path)
	if err != nil {
		return err
	}
	if exists {
		if err := disk.Delete(ctx, file.Path); err != nil {
			return err
		}
	}
	return softDeleteFileRecord(ctx, file)
}

func (s *S3Destination) Download(ctx context.Context, file *models.File) *web.Response {
	disk, err := s.resolveDisk(ctx)
	if err != nil {
		return web.Fail(err)
	}
	url, err := disk.TemporaryURL(ctx, file.Path, 30*time.Minute,
		storage.DownloadAs(file.Filename),
		storage.ContentType("application/zip"),
	)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Location(url)
}
