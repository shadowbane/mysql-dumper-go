package destinations

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type Destination interface {
	ID() string
	Disk() string
	Store(ctx context.Context, backupLogID, tempFilePath, filename string) (storedPath string, err error)
	DeleteFile(ctx context.Context, file *models.File) error
	Download(ctx context.Context, file *models.File) *web.Response
}

// ConnectionTester is an optional interface implemented by destinations that
// support non-destructive connection health checks from the admin UI.
type ConnectionTester interface {
	TestConnection(ctx context.Context) error
}

// CapacityChecker is an optional interface implemented by filesystem-backed
// destinations (Local and SFTP) to report total and available disk space.
type CapacityChecker interface {
	StorageCapacity(ctx context.Context) (*models.DestinationStorageCapacity, error)
}

// CanDownload reports whether direct backup downloads are allowed for d.
// Only S3-compatible destinations are downloadable (via presigned URLs).
func CanDownload(d Destination) bool {
	_, ok := d.(*S3Destination)
	return ok
}

func joinRemotePath(base, name string) string {
	b := strings.Trim(strings.TrimSpace(base), "/")
	n := strings.TrimLeft(strings.TrimSpace(name), "/")
	if b == "" {
		return n
	}
	return path.Join(b, n)
}

func computeFileMD5(filePath string) (string, int64, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	h := md5.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func createFileRecord(ctx context.Context, backupLogID, destID, disk, filename, storedPath string, sizeBytes int64, md5Hash string) (*models.File, error) {
	mime := "application/zip"
	morphType := models.BackupLogMorphType
	fileableID := backupLogID
	label := destID
	hash := md5Hash
	now := time.Now().UTC()

	rec := models.File{
		Filename:     filename,
		Path:         storedPath,
		Disk:         disk,
		Label:        &label,
		MimeType:     &mime,
		SizeBytes:    sizeBytes,
		FileableType: &morphType,
		FileableID:   &fileableID,
		IsPublic:     false,
		Hash:         &hash,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := model.Create(ctx, &rec); err != nil {
		return nil, fmt.Errorf("create file record: %w", err)
	}
	return &rec, nil
}

func softDeleteFileRecord(ctx context.Context, file *models.File) error {
	now := time.Now().UTC()
	file.DeletedAt = &now
	file.UpdatedAt = now
	return model.Save(ctx, file)
}
