package models

import (
	"fmt"
	"math"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

type BackupStatus string

const (
	StatusPending               BackupStatus = "Pending"
	StatusRunning               BackupStatus = "Running"
	StatusBackupReady           BackupStatus = "Backup Ready"
	StatusStoringToDestinations BackupStatus = "Storing to Destinations"
	StatusCompleted             BackupStatus = "Completed"
	StatusPartiallyFailed       BackupStatus = "Partially Failed"
	StatusFailed                BackupStatus = "Failed"
)

type BackupType string

const (
	BackupTypeManual    BackupType = "Manual"
	BackupTypeAutomated BackupType = "Automated"
)

const BackupLogMorphType = `App\Models\BackupLog`

type BackupLog struct {
	model.Model

	ID            string                      `json:"id" db:",ulid"`
	DataSourceID  string                      `json:"data_source_id"`
	ScheduleID    *string                     `json:"schedule_id"`
	Status        BackupStatus                `json:"status"`
	Type          BackupType                  `json:"type"`
	Disk          *string                     `json:"disk"`
	Filename      *string                     `json:"filename"`
	FilePath      *string                     `json:"file_path"`
	FileSize      *int64                      `json:"file_size"`
	FileDeletedAt *time.Time                  `json:"file_deleted_at"`
	Warnings      *db.JSON[[]map[string]any]  `json:"warnings"`
	Errors        *db.JSON[[]map[string]any]  `json:"errors"`
	Metadata      *db.JSON[map[string]any]    `json:"metadata"`
	Locked        bool                        `json:"locked" db:",default"`
	StartedAt     *time.Time                  `json:"started_at"`
	CompletedAt   *time.Time                  `json:"completed_at"`
	CreatedAt     time.Time                   `json:"created_at"`
	UpdatedAt     time.Time                   `json:"updated_at"`

	DataSource      *DataSource         `json:"data_source,omitempty" db:"-"`
	Timelines       []BackupLogTimeline `json:"timelines,omitempty" db:"-"`
	Files           []File              `json:"files,omitempty" db:"-"`
	HumanSize       string              `json:"human_size" db:"-"`
	HumanDuration   string              `json:"human_duration" db:"-"`
	IsFileAvailable bool                `json:"is_file_available" db:"-"`
}

func (BackupLog) TableName() string { return "backup_logs" }

func (b BackupLog) IsTerminal() bool {
	switch b.Status {
	case StatusCompleted, StatusPartiallyFailed, StatusFailed:
		return true
	default:
		return false
	}
}

func (b BackupLog) IsHealthy() bool {
	return b.Status == StatusCompleted && b.CompletedAt != nil && b.CompletedAt.After(time.Now().Add(-24*time.Hour))
}

func (b BackupLog) ComputeHumanSize() string {
	var bytes int64
	if b.FileSize != nil {
		bytes = *b.FileSize
	}
	if bytes == 0 && len(b.Files) > 0 {
		for _, f := range b.Files {
			if f.DeletedAt == nil && f.SizeBytes > bytes {
				bytes = f.SizeBytes
			}
		}
	}
	if bytes == 0 {
		return "Unknown"
	}
	return FormatBytes(bytes)
}

func (b BackupLog) ComputeHumanDuration() string {
	if b.StartedAt == nil || b.CompletedAt == nil {
		return "N/A"
	}
	d := b.CompletedAt.Sub(*b.StartedAt)
	if d < 0 {
		return "N/A"
	}
	return FormatDuration(d)
}

func (b BackupLog) ComputeFileAvailable() bool {
	if b.Status != StatusCompleted && b.Status != StatusPartiallyFailed {
		return false
	}
	for _, f := range b.Files {
		if f.DeletedAt == nil {
			return true
		}
	}
	return false
}

func (b *BackupLog) PopulateComputed() {
	b.HumanSize = b.ComputeHumanSize()
	b.HumanDuration = b.ComputeHumanDuration()
	b.IsFileAvailable = b.ComputeFileAvailable()

	var prev *time.Time
	for i := range b.Timelines {
		t := &b.Timelines[i]
		if prev != nil {
			sec := t.CreatedAt.Sub(*prev).Seconds()
			if sec < 0 {
				sec = 0
			}
			t.DurationFromPrevious = &sec
			t.HumanDurationFromPrevious = FormatDuration(time.Duration(sec * float64(time.Second)))
		}
		cp := t.CreatedAt
		prev = &cp
	}
}

func (b BackupLog) WorkflowRunID() string {
	if b.Metadata == nil {
		return ""
	}
	if v, ok := b.Metadata.V["workflow_run_id"].(string); ok {
		return v
	}
	return ""
}

type BackupLogTimeline struct {
	model.Model

	ID          int64                    `json:"id"`
	BackupLogID string                   `json:"backup_log_id"`
	Status      BackupStatus             `json:"status"`
	Metadata    *db.JSON[map[string]any] `json:"metadata"`
	CreatedAt   time.Time                `json:"created_at"`
	UpdatedAt   time.Time                `json:"updated_at"`

	DurationFromPrevious      *float64 `json:"duration_from_previous" db:"-"`
	HumanDurationFromPrevious string   `json:"human_duration_from_previous" db:"-"`
}

func (BackupLogTimeline) TableName() string { return "backup_log_timelines" }

func FormatBytes(bytes int64) string {
	if bytes <= 0 {
		return "0 B"
	}
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	val := float64(bytes)
	idx := 0
	for val >= 1024 && idx < len(units)-1 {
		val /= 1024
		idx++
	}
	return fmt.Sprintf("%.2f %s", math.Round(val*100)/100, units[idx])
}

func FormatDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	secs := int(math.Round(d.Seconds()))
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	mins := secs / 60
	rem := secs % 60
	if mins < 60 {
		if rem == 0 {
			return fmt.Sprintf("%dm", mins)
		}
		return fmt.Sprintf("%dm %ds", mins, rem)
	}
	hours := mins / 60
	remMins := mins % 60
	return fmt.Sprintf("%dh %dm", hours, remMins)
}
