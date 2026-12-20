package destinations

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"app/models"
)

type S3Destination struct {
	disk string
	path string
}

func NewS3(disk, basePath string) *S3Destination {
	return &S3Destination{disk: disk, path: basePath}
}

func (s *S3Destination) ID() string   { return "s3_" + s.disk }
func (s *S3Destination) Disk() string { return s.disk }

func (s *S3Destination) Store(ctx context.Context, backupLogID, tempFilePath, filename string) (string, error) {
	finalPath := joinRemotePath(s.path, filename)
	disk := storage.From(ctx).Disk(s.disk)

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
	disk := storage.From(ctx).Disk(s.disk)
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
	disk := storage.From(ctx).Disk(s.disk)
	url, err := disk.TemporaryURL(ctx, file.Path, 30*time.Minute,
		storage.DownloadAs(file.Filename),
		storage.ContentType("application/zip"),
	)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Location(url)
}
