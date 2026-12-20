package queuestatus

import (
	"context"
	"os"
	"runtime"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/queue"
	"go.laravel.com/workflow"
)

const (
	// Exact cache keys checked by go.laravel.com's queue:work worker loop.
	RestartCacheKey   = "laravel:queue-restart"
	AllPausedCacheKey = "laravel:queues-paused"
	signalsTTL        = 10 * 365 * 24 * time.Hour

	HeartbeatCacheKey = "app:queue:worker_heartbeat:v1"
	heartbeatTTL      = 24 * time.Hour
)

func PausedCacheKey(connection, queueName string) string {
	return "laravel:queue-paused:" + connection + ":" + queueName
}

type WorkerHeartbeat struct {
	Hostname      string     `json:"hostname"`
	PID           int        `json:"pid"`
	GoVersion     string     `json:"go_version"`
	LastSeenAt    time.Time  `json:"last_seen_at"`
	LastJobName   string     `json:"last_job_name,omitempty"`
	LastJobStatus string     `json:"last_job_status,omitempty"`
	LastPingMs    *int64     `json:"last_ping_ms,omitempty"`
	LastPingAt    *time.Time `json:"last_ping_at,omitempty"`
}

type SizesView struct {
	Supported     bool       `json:"supported"`
	Pending       int64      `json:"pending"`
	Delayed       int64      `json:"delayed"`
	Reserved      int64      `json:"reserved"`
	Total         int64      `json:"total"`
	OldestPending *time.Time `json:"oldest_pending"`
}

type WorkflowSummary struct {
	Pending int `json:"pending"`
	Running int `json:"running"`
	Waiting int `json:"waiting"`
	Overdue int `json:"overdue"`
	Failed  int `json:"failed"`
}

type StatusSnapshot struct {
	Connection       string           `json:"connection"`
	QueueName        string           `json:"queue_name"`
	ConnectionOK     bool             `json:"connection_ok"`
	ConnectionError  string           `json:"connection_error,omitempty"`
	Paused           bool             `json:"paused"`
	AllPaused        bool             `json:"all_paused"`
	LastRestartAt    string           `json:"last_restart_at,omitempty"`
	Sizes            SizesView        `json:"sizes"`
	FailedCount      int              `json:"failed_count"`
	Worker           *WorkerHeartbeat `json:"worker"`
	Workflows        WorkflowSummary  `json:"workflows"`
	CheckedAt        time.Time        `json:"checked_at"`
}

func RecordJobActivity(ctx context.Context, jobName, status string) {
	now := time.Now().UTC()
	hb, _, _ := cache.Get[WorkerHeartbeat](ctx, HeartbeatCacheKey)
	host, _ := os.Hostname()
	hb.Hostname = host
	hb.PID = os.Getpid()
	hb.GoVersion = runtime.Version()
	hb.LastSeenAt = now
	if jobName != "" {
		hb.LastJobName = jobName
	}
	if status != "" {
		hb.LastJobStatus = status
	}
	_ = cache.Put(ctx, HeartbeatCacheKey, hb, heartbeatTTL)
}

func RecordPing(ctx context.Context, requestedAt time.Time) {
	now := time.Now().UTC()
	hb, _, _ := cache.Get[WorkerHeartbeat](ctx, HeartbeatCacheKey)
	host, _ := os.Hostname()
	hb.Hostname = host
	hb.PID = os.Getpid()
	hb.GoVersion = runtime.Version()
	hb.LastSeenAt = now
	hb.LastJobName = "jobs.QueueHeartbeat"
	hb.LastJobStatus = "succeeded"
	ms := now.Sub(requestedAt).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	hb.LastPingMs = &ms
	hb.LastPingAt = &now
	_ = cache.Put(ctx, HeartbeatCacheKey, hb, heartbeatTTL)
}

// SignalRestart writes the exact timestamp key that queue:work watches so every
// worker finishes its active job and exits cleanly (Supervisor auto-restarts it).
func SignalRestart(ctx context.Context) (string, error) {
	ts := time.Now().UTC().Format(time.RFC3339Nano)
	if err := cache.Put(ctx, RestartCacheKey, ts, signalsTTL); err != nil {
		return "", err
	}
	return ts, nil
}

func Pause(ctx context.Context, connection, queueName string) error {
	return cache.Put(ctx, PausedCacheKey(connection, queueName), true, signalsTTL)
}

func Resume(ctx context.Context, connection, queueName string) error {
	_ = cache.Forget(ctx, PausedCacheKey(connection, queueName))
	_ = cache.Forget(ctx, AllPausedCacheKey)
	return nil
}

func DefaultConnectionAndQueue(ctx context.Context) (string, string) {
	q := queue.From(ctx)
	conn := q.DefaultConnection()
	name, ok := q.QueueOf(conn)
	if !ok || strings.TrimSpace(name) == "" {
		name = "default"
	}
	return conn, name
}

func Inspect(ctx context.Context) (StatusSnapshot, []queue.FailedJob, error) {
	q := queue.From(ctx)
	conn, queueName := DefaultConnectionAndQueue(ctx)

	snap := StatusSnapshot{
		Connection:   conn,
		QueueName:    queueName,
		ConnectionOK: true,
		CheckedAt:    time.Now().UTC(),
	}

	if err := q.CheckConnection(conn); err != nil {
		snap.ConnectionOK = false
		snap.ConnectionError = err.Error()
	}

	if sizes, supported, err := q.Sizes(ctx, conn, queueName); err == nil && supported {
		snap.Sizes = SizesView{
			Supported: true,
			Pending:   sizes.Pending,
			Delayed:   sizes.Delayed,
			Reserved:  sizes.Reserved,
			Total:     sizes.Total(),
		}
		if !sizes.OldestPending.IsZero() {
			t := sizes.OldestPending.UTC()
			snap.Sizes.OldestPending = &t
		}
	}

	if allPaused, err := cache.Has(ctx, AllPausedCacheKey); err == nil {
		snap.AllPaused = allPaused
	}
	if qPaused, err := cache.Has(ctx, PausedCacheKey(conn, queueName)); err == nil {
		snap.Paused = qPaused || snap.AllPaused
	}
	if ts, ok, err := cache.Get[string](ctx, RestartCacheKey); err == nil && ok {
		snap.LastRestartAt = ts
	}
	if hb, ok, err := cache.Get[WorkerHeartbeat](ctx, HeartbeatCacheKey); err == nil && ok && !hb.LastSeenAt.IsZero() {
		hbCopy := hb
		snap.Worker = &hbCopy
	}

	var failed []queue.FailedJob
	if f := q.Failed(); f != nil {
		if list, err := f.All(ctx); err == nil {
			failed = list
			snap.FailedCount = len(list)
		}
	}

	if wf := workflow.From(ctx); wf != nil && wf.Store() != nil {
		store := wf.Store()
		if overdue, err := store.Overdue(ctx, snap.CheckedAt); err == nil {
			snap.Workflows.Overdue = len(overdue)
		}
		if runs, err := store.List(ctx, workflow.Filter{Limit: 100}); err == nil {
			for _, run := range runs {
				switch strings.ToLower(string(run.Status)) {
				case "pending":
					snap.Workflows.Pending++
				case "running":
					snap.Workflows.Running++
				case "waiting":
					snap.Workflows.Waiting++
				case "failed":
					snap.Workflows.Failed++
				}
			}
		}
	}

	return snap, failed, nil
}
