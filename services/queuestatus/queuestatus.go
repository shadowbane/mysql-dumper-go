package queuestatus

import (
	"context"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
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

	QueueMail    = "mail"
	QueueBackups = "backups"

	HeartbeatCacheKey       = "app:queue:worker_heartbeat:v1"
	WorkersCacheKey         = "app:queue:workers:v1"
	QueueHeartbeatsCacheKey = "app:queue:queue_heartbeats:v1"
	TelemetryCacheKey       = "app:queue:telemetry:v1"
	heartbeatTTL            = 24 * time.Hour
	telemetryTTL            = 24 * time.Hour

	HeartbeatIdleWindow      = 4*time.Minute + 30*time.Second
	HeartbeatStaleThreshold  = 7 * time.Minute
	HeartbeatIntervalSeconds = 300

	maxRecentJobs        = 50
	maxThroughputMinutes = 60
	maxErrorLength       = 500
	maxRecentWorkflows   = 25
)

var telemetryMu sync.Mutex

func MonitoredQueues() []string {
	return []string{QueueMail, QueueBackups}
}

func IsMonitoredQueue(name string) bool {
	return name == QueueMail || name == QueueBackups
}

func queueMeta(name string) (label, description string) {
	switch name {
	case QueueMail:
		return "Mail", "Login tokens & transactional email"
	case QueueBackups:
		return "Backups", "Database dumps & remote storage delivery"
	default:
		return name, "Background jobs"
	}
}

func PausedCacheKey(connection, queueName string) string {
	return "laravel:queue-paused:" + connection + ":" + queueName
}

func IsHeartbeatJob(name string) bool {
	return name == "app/jobs.QueueHeartbeat" ||
		name == "jobs.QueueHeartbeat" ||
		name == "QueueHeartbeat" ||
		strings.HasSuffix(name, ".QueueHeartbeat")
}

func IsPaused(ctx context.Context, connection, queueName string) bool {
	if allPaused, err := cache.Has(ctx, AllPausedCacheKey); err == nil && allPaused {
		return true
	}
	if qPaused, err := cache.Has(ctx, PausedCacheKey(connection, queueName)); err == nil && qPaused {
		return true
	}
	return false
}

func ShouldDispatchIdleHeartbeatForQueue(ctx context.Context, queueName string) bool {
	conn, defaultQueue := DefaultConnectionAndQueue(ctx)
	if strings.TrimSpace(queueName) == "" {
		queueName = defaultQueue
	}
	if IsPaused(ctx, conn, queueName) {
		return false
	}
	qMap, ok, err := cache.Get[map[string]WorkerHeartbeat](ctx, QueueHeartbeatsCacheKey)
	if err == nil && ok {
		if hb, exists := qMap[queueName]; exists && !hb.LastSeenAt.IsZero() && time.Since(hb.LastSeenAt) < HeartbeatIdleWindow {
			return false
		}
	}
	return true
}

func ShouldDispatchIdleHeartbeat(ctx context.Context) bool {
	for _, qName := range MonitoredQueues() {
		if ShouldDispatchIdleHeartbeatForQueue(ctx, qName) {
			return true
		}
	}
	return false
}

type WorkerHeartbeat struct {
	Hostname      string     `json:"hostname"`
	PID           int        `json:"pid"`
	GoVersion     string     `json:"go_version"`
	Queues        []string   `json:"queues,omitempty"`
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

type QueueOverview struct {
	Name        string     `json:"name"`
	Label       string     `json:"label"`
	Description string     `json:"description"`
	Paused      bool       `json:"paused"`
	Health      string     `json:"health"`
	Sizes       SizesView  `json:"sizes"`
	LastSeenAt  *time.Time `json:"last_seen_at,omitempty"`
	LastPingMs  *int64     `json:"last_ping_ms,omitempty"`
}

type WorkflowSummary struct {
	Pending int `json:"pending"`
	Running int `json:"running"`
	Waiting int `json:"waiting"`
	Overdue int `json:"overdue"`
	Failed  int `json:"failed"`
}

type RecentJob struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Connection string    `json:"connection"`
	Queue      string    `json:"queue"`
	Status     string    `json:"status"`
	Attempt    int       `json:"attempt"`
	DurationMs int64     `json:"duration_ms"`
	Error      string    `json:"error,omitempty"`
	Hostname   string    `json:"hostname"`
	PID        int       `json:"pid"`
	FinishedAt time.Time `json:"finished_at"`
}

type ThroughputPoint struct {
	Minute    time.Time `json:"minute"`
	Processed int       `json:"processed"`
	Failed    int       `json:"failed"`
}

type JobMetric struct {
	Name         string    `json:"name"`
	Processed    int64     `json:"processed"`
	Failed       int64     `json:"failed"`
	TotalMs      int64     `json:"-"`
	AvgRuntimeMs int64     `json:"avg_runtime_ms"`
	MaxRuntimeMs int64     `json:"max_runtime_ms"`
	LastRunAt    time.Time `json:"last_run_at"`
}

type QueueMetrics struct {
	JobsPastHour   int               `json:"jobs_past_hour"`
	FailedPastHour int               `json:"failed_past_hour"`
	JobsPerMinute  float64           `json:"jobs_per_minute"`
	AvgRuntimeMs   int64             `json:"avg_runtime_ms"`
	MaxRuntimeMs   int64             `json:"max_runtime_ms"`
	Throughput     []ThroughputPoint `json:"throughput"`
	JobMetrics     []JobMetric       `json:"job_metrics"`
}

type WorkflowRunRow struct {
	ID         string            `json:"id"`
	Workflow   string            `json:"workflow"`
	Status     string            `json:"status"`
	Error      string            `json:"error,omitempty"`
	CreatedAt  time.Time         `json:"created_at"`
	FinishedAt *time.Time        `json:"finished_at,omitempty"`
	WakeAt     *time.Time        `json:"wake_at,omitempty"`
	DurationMs *int64            `json:"duration_ms,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type StatusSnapshot struct {
	Connection               string            `json:"connection"`
	QueueName                string            `json:"queue_name"`
	ConnectionOK             bool              `json:"connection_ok"`
	ConnectionError          string            `json:"connection_error,omitempty"`
	Paused                   bool              `json:"paused"`
	AllPaused                bool              `json:"all_paused"`
	LastRestartAt            string            `json:"last_restart_at,omitempty"`
	Sizes                    SizesView         `json:"sizes"`
	Queues                   []QueueOverview   `json:"queues"`
	FailedCount              int               `json:"failed_count"`
	Worker                   *WorkerHeartbeat  `json:"worker"`
	WorkerHealth             string            `json:"worker_health"`
	HeartbeatIntervalSeconds int               `json:"heartbeat_interval_seconds"`
	Workers                  []WorkerHeartbeat `json:"workers"`
	Metrics                  QueueMetrics      `json:"metrics"`
	RecentJobs               []RecentJob       `json:"recent_jobs"`
	RecentWorkflows          []WorkflowRunRow  `json:"recent_workflows"`
	Workflows                WorkflowSummary   `json:"workflows"`
	CheckedAt                time.Time         `json:"checked_at"`
}

type throughputCounts struct {
	Processed int `json:"processed"`
	Failed    int `json:"failed"`
}

type storedJobMetric struct {
	Processed    int64     `json:"processed"`
	Failed       int64     `json:"failed"`
	TotalMs      int64     `json:"total_ms"`
	MaxRuntimeMs int64     `json:"max_runtime_ms"`
	LastRunAt    time.Time `json:"last_run_at"`
}

type telemetryStore struct {
	RecentJobs []RecentJob                 `json:"recent_jobs"`
	Buckets    map[string]throughputCounts `json:"buckets"`
	Jobs       map[string]*storedJobMetric `json:"jobs"`
}

func mergeQueues(existing []string, queueName string) []string {
	set := make(map[string]struct{}, len(existing)+1)
	for _, q := range existing {
		if q = strings.TrimSpace(q); q != "" {
			set[q] = struct{}{}
		}
	}
	if q := strings.TrimSpace(queueName); q != "" {
		set[q] = struct{}{}
	}
	out := make([]string, 0, len(set))
	for q := range set {
		out = append(out, q)
	}
	sort.Strings(out)
	return out
}

func upsertWorker(ctx context.Context, hb WorkerHeartbeat, queueName string) {
	workers, _, _ := cache.Get[map[string]WorkerHeartbeat](ctx, WorkersCacheKey)
	if workers == nil {
		workers = make(map[string]WorkerHeartbeat)
	}
	cutoff := time.Now().UTC().Add(-heartbeatTTL)
	for k, w := range workers {
		if w.LastSeenAt.Before(cutoff) {
			delete(workers, k)
		}
	}
	key := fmt.Sprintf("%s:%d", hb.Hostname, hb.PID)
	existing := workers[key]
	hb.Queues = mergeQueues(existing.Queues, queueName)
	workers[key] = hb
	_ = cache.Put(ctx, WorkersCacheKey, workers, heartbeatTTL)
}

func upsertQueueHeartbeat(ctx context.Context, queueName string, hb WorkerHeartbeat) {
	if strings.TrimSpace(queueName) == "" {
		return
	}
	qMap, _, _ := cache.Get[map[string]WorkerHeartbeat](ctx, QueueHeartbeatsCacheKey)
	if qMap == nil {
		qMap = make(map[string]WorkerHeartbeat)
	}
	cutoff := time.Now().UTC().Add(-heartbeatTTL)
	for k, w := range qMap {
		if w.LastSeenAt.Before(cutoff) {
			delete(qMap, k)
		}
	}
	qHB := hb
	qHB.Queues = []string{queueName}
	qMap[queueName] = qHB
	_ = cache.Put(ctx, QueueHeartbeatsCacheKey, qMap, heartbeatTTL)
}

func normalizeQueueName(ctx context.Context, queueName string) string {
	if q := strings.TrimSpace(queueName); q != "" {
		return q
	}
	_, defaultQueue := DefaultConnectionAndQueue(ctx)
	return defaultQueue
}

func RecordJobActivity(ctx context.Context, queueName, jobName, status string) {
	telemetryMu.Lock()
	defer telemetryMu.Unlock()

	queueName = normalizeQueueName(ctx, queueName)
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
	upsertWorker(ctx, hb, queueName)
	upsertQueueHeartbeat(ctx, queueName, hb)
}

func RecordPing(ctx context.Context, queueName string, requestedAt time.Time) {
	telemetryMu.Lock()
	defer telemetryMu.Unlock()

	queueName = normalizeQueueName(ctx, queueName)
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
	upsertWorker(ctx, hb, queueName)
	upsertQueueHeartbeat(ctx, queueName, hb)
}

func RecordJobProcessed(ctx context.Context, ev queue.JobProcessed) {
	RecordJobActivity(ctx, ev.Job.Queue, ev.Job.Name, ev.Outcome.String())
	if IsHeartbeatJob(ev.Job.Name) {
		return
	}

	telemetryMu.Lock()
	defer telemetryMu.Unlock()

	now := time.Now().UTC()
	store, _, _ := cache.Get[telemetryStore](ctx, TelemetryCacheKey)
	if store.Buckets == nil {
		store.Buckets = make(map[string]throughputCounts)
	}
	if store.Jobs == nil {
		store.Jobs = make(map[string]*storedJobMetric)
	}

	host, _ := os.Hostname()
	durMs := ev.Duration.Milliseconds()
	if durMs < 0 {
		durMs = 0
	}

	errText := ""
	if ev.Err != nil {
		errText = ev.Err.Error()
		if len(errText) > maxErrorLength {
			errText = errText[:maxErrorLength] + "..."
		}
	}

	recent := RecentJob{
		ID:         string(ev.Job.ID),
		Name:       ev.Job.Name,
		Connection: ev.Job.Connection,
		Queue:      ev.Job.Queue,
		Status:     ev.Outcome.String(),
		Attempt:    ev.Job.Attempt,
		DurationMs: durMs,
		Error:      errText,
		Hostname:   host,
		PID:        os.Getpid(),
		FinishedAt: now,
	}
	store.RecentJobs = append([]RecentJob{recent}, store.RecentJobs...)
	if len(store.RecentJobs) > maxRecentJobs {
		store.RecentJobs = store.RecentJobs[:maxRecentJobs]
	}

	minuteKey := now.Truncate(time.Minute).Format("2006-01-02T15:04")
	bucket := store.Buckets[minuteKey]
	bucket.Processed++
	if ev.Outcome == queue.Failed {
		bucket.Failed++
	}
	store.Buckets[minuteKey] = bucket

	oldestAllowed := now.Truncate(time.Minute).Add(-time.Duration(maxThroughputMinutes-1) * time.Minute)
	for k := range store.Buckets {
		t, err := time.Parse("2006-01-02T15:04", k)
		if err != nil || t.Before(oldestAllowed) {
			delete(store.Buckets, k)
		}
	}

	jm, ok := store.Jobs[ev.Job.Name]
	if !ok || jm == nil {
		jm = &storedJobMetric{}
		store.Jobs[ev.Job.Name] = jm
	}
	jm.Processed++
	if ev.Outcome == queue.Failed {
		jm.Failed++
	}
	jm.TotalMs += durMs
	if durMs > jm.MaxRuntimeMs {
		jm.MaxRuntimeMs = durMs
	}
	jm.LastRunAt = now

	_ = cache.Put(ctx, TelemetryCacheKey, store, telemetryTTL)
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

func PauseAll(ctx context.Context) error {
	return cache.Put(ctx, AllPausedCacheKey, true, signalsTTL)
}

func Resume(ctx context.Context, connection, queueName string) error {
	if allPaused, err := cache.Has(ctx, AllPausedCacheKey); err == nil && allPaused {
		// Preserve pause state for the other monitored queues when unpausing a single queue.
		for _, other := range MonitoredQueues() {
			if other != queueName {
				_ = Pause(ctx, connection, other)
			}
		}
		_ = cache.Forget(ctx, AllPausedCacheKey)
	}
	_ = cache.Forget(ctx, PausedCacheKey(connection, queueName))
	return nil
}

func ResumeAll(ctx context.Context, connection string) error {
	_ = cache.Forget(ctx, AllPausedCacheKey)
	for _, qName := range MonitoredQueues() {
		_ = cache.Forget(ctx, PausedCacheKey(connection, qName))
	}
	_, defaultQueue := DefaultConnectionAndQueue(ctx)
	if !slices.Contains(MonitoredQueues(), defaultQueue) {
		_ = cache.Forget(ctx, PausedCacheKey(connection, defaultQueue))
	}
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

func buildMetrics(store telemetryStore, checkedAt time.Time) (QueueMetrics, []RecentJob) {
	startMinute := checkedAt.UTC().Truncate(time.Minute).Add(-time.Duration(maxThroughputMinutes-1) * time.Minute)
	throughput := make([]ThroughputPoint, maxThroughputMinutes)

	jobsPastHour := 0
	failedPastHour := 0
	for i := 0; i < maxThroughputMinutes; i++ {
		m := startMinute.Add(time.Duration(i) * time.Minute)
		key := m.Format("2006-01-02T15:04")
		counts := store.Buckets[key]
		throughput[i] = ThroughputPoint{
			Minute:    m,
			Processed: counts.Processed,
			Failed:    counts.Failed,
		}
		jobsPastHour += counts.Processed
		failedPastHour += counts.Failed
	}

	jobMetrics := make([]JobMetric, 0, len(store.Jobs))
	var totalProcessed int64
	var totalDurationMs int64
	var maxRuntimeMs int64
	for name, jm := range store.Jobs {
		if jm == nil {
			continue
		}
		var avgMs int64
		if jm.Processed > 0 {
			avgMs = jm.TotalMs / jm.Processed
		}
		jobMetrics = append(jobMetrics, JobMetric{
			Name:         name,
			Processed:    jm.Processed,
			Failed:       jm.Failed,
			TotalMs:      jm.TotalMs,
			AvgRuntimeMs: avgMs,
			MaxRuntimeMs: jm.MaxRuntimeMs,
			LastRunAt:    jm.LastRunAt,
		})
		totalProcessed += jm.Processed
		totalDurationMs += jm.TotalMs
		if jm.MaxRuntimeMs > maxRuntimeMs {
			maxRuntimeMs = jm.MaxRuntimeMs
		}
	}

	sort.Slice(jobMetrics, func(i, j int) bool {
		if jobMetrics[i].Processed != jobMetrics[j].Processed {
			return jobMetrics[i].Processed > jobMetrics[j].Processed
		}
		return jobMetrics[i].Name < jobMetrics[j].Name
	})

	var overallAvgMs int64
	if totalProcessed > 0 {
		overallAvgMs = totalDurationMs / totalProcessed
	}

	recentJobs := store.RecentJobs
	if recentJobs == nil {
		recentJobs = []RecentJob{}
	}

	return QueueMetrics{
		JobsPastHour:   jobsPastHour,
		FailedPastHour: failedPastHour,
		JobsPerMinute:  math.Round((float64(jobsPastHour)/float64(maxThroughputMinutes))*100) / 100,
		AvgRuntimeMs:   overallAvgMs,
		MaxRuntimeMs:   maxRuntimeMs,
		Throughput:     throughput,
		JobMetrics:     jobMetrics,
	}, recentJobs
}

func Inspect(ctx context.Context) (StatusSnapshot, []queue.FailedJob, error) {
	q := queue.From(ctx)
	conn, queueName := DefaultConnectionAndQueue(ctx)

	snap := StatusSnapshot{
		Connection:               conn,
		QueueName:                queueName,
		ConnectionOK:             true,
		HeartbeatIntervalSeconds: HeartbeatIntervalSeconds,
		Queues:                   make([]QueueOverview, 0, len(MonitoredQueues())),
		Workers:                  []WorkerHeartbeat{},
		RecentJobs:               []RecentJob{},
		RecentWorkflows:          []WorkflowRunRow{},
		CheckedAt:                time.Now().UTC(),
	}

	if err := q.CheckConnection(conn); err != nil {
		snap.ConnectionOK = false
		snap.ConnectionError = err.Error()
	}

	if allPaused, err := cache.Has(ctx, AllPausedCacheKey); err == nil {
		snap.AllPaused = allPaused
	}

	qHeartbeats, _, _ := cache.Get[map[string]WorkerHeartbeat](ctx, QueueHeartbeatsCacheKey)

	allMonitoredPaused := true
	anyQueueStale := false
	for _, mQueue := range MonitoredQueues() {
		label, desc := queueMeta(mQueue)
		qPaused := snap.AllPaused
		if !qPaused {
			if p, err := cache.Has(ctx, PausedCacheKey(conn, mQueue)); err == nil {
				qPaused = p
			}
		}
		if !qPaused {
			allMonitoredPaused = false
		}

		var qSizes SizesView
		if sizes, supported, err := q.Sizes(ctx, conn, mQueue); err == nil && supported {
			qSizes = SizesView{
				Supported: true,
				Pending:   sizes.Pending,
				Delayed:   sizes.Delayed,
				Reserved:  sizes.Reserved,
				Total:     sizes.Total(),
			}
			if !sizes.OldestPending.IsZero() {
				t := sizes.OldestPending.UTC()
				qSizes.OldestPending = &t
			}

			snap.Sizes.Supported = true
			snap.Sizes.Pending += qSizes.Pending
			snap.Sizes.Delayed += qSizes.Delayed
			snap.Sizes.Reserved += qSizes.Reserved
			snap.Sizes.Total += qSizes.Total
			if qSizes.OldestPending != nil && (snap.Sizes.OldestPending == nil || qSizes.OldestPending.Before(*snap.Sizes.OldestPending)) {
				t := *qSizes.OldestPending
				snap.Sizes.OldestPending = &t
			}
		}

		ov := QueueOverview{
			Name:        mQueue,
			Label:       label,
			Description: desc,
			Paused:      qPaused,
			Sizes:       qSizes,
		}

		if qHB, ok := qHeartbeats[mQueue]; ok && !qHB.LastSeenAt.IsZero() {
			t := qHB.LastSeenAt.UTC()
			ov.LastSeenAt = &t
			ov.LastPingMs = qHB.LastPingMs
		}

		switch {
		case ov.Paused:
			ov.Health = "paused"
		case ov.LastSeenAt == nil:
			ov.Health = "unknown"
		case snap.CheckedAt.Sub(*ov.LastSeenAt) <= HeartbeatStaleThreshold:
			ov.Health = "active"
		default:
			ov.Health = "stale"
			anyQueueStale = true
		}

		snap.Queues = append(snap.Queues, ov)
	}

	snap.Paused = snap.AllPaused || allMonitoredPaused

	if ts, ok, err := cache.Get[string](ctx, RestartCacheKey); err == nil && ok {
		snap.LastRestartAt = ts
	}
	if hb, ok, err := cache.Get[WorkerHeartbeat](ctx, HeartbeatCacheKey); err == nil && ok && !hb.LastSeenAt.IsZero() {
		hbCopy := hb
		snap.Worker = &hbCopy
	}

	if workersMap, ok, err := cache.Get[map[string]WorkerHeartbeat](ctx, WorkersCacheKey); err == nil && ok && len(workersMap) > 0 {
		workers := make([]WorkerHeartbeat, 0, len(workersMap))
		for _, w := range workersMap {
			if !w.LastSeenAt.IsZero() {
				workers = append(workers, w)
			}
		}
		sort.Slice(workers, func(i, j int) bool {
			return workers[i].LastSeenAt.After(workers[j].LastSeenAt)
		})
		snap.Workers = workers
	} else if snap.Worker != nil {
		snap.Workers = []WorkerHeartbeat{*snap.Worker}
	}

	switch {
	case snap.Paused:
		snap.WorkerHealth = "paused"
	case snap.Worker == nil || snap.Worker.LastSeenAt.IsZero():
		snap.WorkerHealth = "unknown"
	case anyQueueStale || snap.CheckedAt.Sub(snap.Worker.LastSeenAt) > HeartbeatStaleThreshold:
		snap.WorkerHealth = "stale"
	default:
		snap.WorkerHealth = "active"
	}

	store, _, _ := cache.Get[telemetryStore](ctx, TelemetryCacheKey)
	snap.Metrics, snap.RecentJobs = buildMetrics(store, snap.CheckedAt)

	var failed []queue.FailedJob
	if f := q.Failed(); f != nil {
		if list, err := f.All(ctx); err == nil {
			failed = list
			snap.FailedCount = len(list)
		}
	}

	if wf := workflow.From(ctx); wf != nil && wf.Store() != nil {
		wfStore := wf.Store()
		if overdue, err := wfStore.Overdue(ctx, snap.CheckedAt); err == nil {
			snap.Workflows.Overdue = len(overdue)
		}
		if runs, err := wfStore.List(ctx, workflow.Filter{Limit: 100}); err == nil {
			for idx, run := range runs {
				statusLower := strings.ToLower(string(run.Status))
				switch statusLower {
				case "pending":
					snap.Workflows.Pending++
				case "running":
					snap.Workflows.Running++
				case "waiting":
					snap.Workflows.Waiting++
				case "failed":
					snap.Workflows.Failed++
				}

				if idx < maxRecentWorkflows {
					row := WorkflowRunRow{
						ID:         string(run.ID),
						Workflow:   run.Workflow,
						Status:     statusLower,
						Error:      run.Error,
						CreatedAt:  run.CreatedAt.UTC(),
						Attributes: run.Attributes,
					}
					if !run.FinishedAt.IsZero() {
						ft := run.FinishedAt.UTC()
						row.FinishedAt = &ft
						dur := ft.Sub(row.CreatedAt).Milliseconds()
						if dur < 0 {
							dur = 0
						}
						row.DurationMs = &dur
					} else if statusLower == "running" {
						dur := snap.CheckedAt.Sub(row.CreatedAt).Milliseconds()
						if dur < 0 {
							dur = 0
						}
						row.DurationMs = &dur
					}
					if !run.WakeAt.IsZero() && !run.Status.Ended() {
						wt := run.WakeAt.UTC()
						row.WakeAt = &wt
					}
					snap.RecentWorkflows = append(snap.RecentWorkflows, row)
				}
			}
		}
	}

	return snap, failed, nil
}
