package feature_test

import (
	"errors"
	"testing"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"

	"app/commands"
	"app/jobs"
	"app/services/queuestatus"
	"app/tests"
	"app/workflows"
)

func TestDedicatedQueueRoutingOptions(t *testing.T) {
	if got := (jobs.SendLoginTokenEmail{}).JobOptions().Queue; got != queuestatus.QueueMail {
		t.Fatalf("expected SendLoginTokenEmail queue %q, got %q", queuestatus.QueueMail, got)
	}
	if got := (workflows.RunBackup{}).WorkflowOptions().Queue; got != queuestatus.QueueBackups {
		t.Fatalf("expected RunBackup workflow queue %q, got %q", queuestatus.QueueBackups, got)
	}
}

func TestQueueMonitorAdminOnlyAndControls(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	memberRole := seedRole(t, ctx, "Member", "member")
	admin := seedUserWithRole(t, ctx, "queue-admin@example.com", "unused", adminRole)
	member := seedUserWithRole(t, ctx, "queue-member@example.com", "unused", memberRole)

	// 1. Members are strictly forbidden from viewing or controlling the queue.
	memberClient := client.ActingAs(&member)
	memberClient.Get("/queue").AssertForbidden()
	memberClient.PostJSON("/queue/restart", map[string]any{}).AssertForbidden()
	memberClient.PostJSON("/queue/pause", map[string]any{}).AssertForbidden()
	memberClient.PostJSON("/queue/workflows/nonexistent/retry", map[string]any{}).AssertForbidden()
	memberClient.PostJSON("/queue/workflows/nonexistent/cancel", map[string]any{}).AssertForbidden()

	// 2. Admin can inspect queue status and sees both monitored queues.
	adminClient := client.ActingAs(&admin)
	adminClient.Get("/queue").
		AssertOK().
		AssertInertia("admin/queue/index").
		AssertProp("status.connection_ok", true).
		AssertProp("status.paused", false).
		AssertProp("status.heartbeat_interval_seconds", queuestatus.HeartbeatIntervalSeconds)

	snap, _, err := queuestatus.Inspect(ctx)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if len(snap.Queues) != 2 || snap.Queues[0].Name != queuestatus.QueueMail || snap.Queues[1].Name != queuestatus.QueueBackups {
		t.Fatalf("expected mail and backups queues in Inspect, got %+v", snap.Queues)
	}

	// 3. Ping dispatches QueueHeartbeat job (sync in test) and updates worker heartbeat.
	adminClient.PostJSON("/queue/ping", map[string]any{}).
		AssertRedirect("/queue")

	hb, ok, err := cache.Get[queuestatus.WorkerHeartbeat](ctx, queuestatus.HeartbeatCacheKey)
	if err != nil || !ok || hb.PID == 0 {
		t.Fatalf("expected worker heartbeat after ping, got ok=%v hb=%+v err=%v", ok, hb, err)
	}

	adminClient.Get("/queue").
		AssertOK().
		AssertProp("status.worker_health", "active")

	// 4. Per-queue Pause & Resume isolate mail vs backups.
	adminClient.PostJSON("/queue/pause?queue=backups", map[string]any{}).
		AssertRedirect("/queue")
	conn, _ := queuestatus.DefaultConnectionAndQueue(ctx)
	if !queuestatus.IsPaused(ctx, conn, queuestatus.QueueBackups) {
		t.Fatalf("expected backups queue to be paused")
	}
	if queuestatus.IsPaused(ctx, conn, queuestatus.QueueMail) {
		t.Fatalf("expected mail queue to remain unpaused")
	}
	adminClient.PostJSON("/queue/resume?queue=backups", map[string]any{}).
		AssertRedirect("/queue")

	// Global Pause & selective Resume keeps the other queue paused.
	adminClient.PostJSON("/queue/pause", map[string]any{}).
		AssertRedirect("/queue")
	adminClient.Get("/queue").
		AssertOK().
		AssertProp("status.paused", true).
		AssertProp("status.worker_health", "paused")

	adminClient.PostJSON("/queue/resume?queue=mail", map[string]any{}).
		AssertRedirect("/queue")
	if queuestatus.IsPaused(ctx, conn, queuestatus.QueueMail) {
		t.Fatalf("expected mail queue to be resumed")
	}
	if !queuestatus.IsPaused(ctx, conn, queuestatus.QueueBackups) {
		t.Fatalf("expected backups queue to stay paused after resuming only mail")
	}

	adminClient.PostJSON("/queue/resume", map[string]any{}).
		AssertRedirect("/queue")
	adminClient.Get("/queue").
		AssertOK().
		AssertProp("status.paused", false)

	// Invalid queue parameter returns 400.
	adminClient.PostJSON("/queue/pause?queue=unknown", map[string]any{}).
		AssertStatus(400)

	// 5. Restart Workers writes laravel:queue-restart signal checked by queue:work.
	adminClient.PostJSON("/queue/restart", map[string]any{}).
		AssertRedirect("/queue")
	ts, ok, err := cache.Get[string](ctx, queuestatus.RestartCacheKey)
	if err != nil || !ok || ts == "" {
		t.Fatalf("expected laravel:queue-restart cache timestamp, got ok=%v ts=%q err=%v", ok, ts, err)
	}

	// 6. Recover workflows endpoint succeeds cleanly, and unknown workflow retry/cancel returns 404.
	adminClient.PostJSON("/queue/recover-workflows", map[string]any{}).
		AssertRedirect("/queue")
	adminClient.PostJSON("/queue/workflows/nonexistent/retry", map[string]any{}).
		AssertStatus(404)
	adminClient.PostJSON("/queue/workflows/nonexistent/cancel", map[string]any{}).
		AssertStatus(404)
}

func TestDispatchIdleHeartbeat(t *testing.T) {
	t.Run("skips all when queues are paused", func(t *testing.T) {
		client := tests.New(t)
		ctx := client.Context()
		fake := queuetest.New(client)

		if err := queuestatus.PauseAll(ctx); err != nil {
			t.Fatalf("PauseAll failed: %v", err)
		}

		if err := commands.DispatchIdleHeartbeat(ctx); err != nil {
			t.Fatalf("DispatchIdleHeartbeat failed: %v", err)
		}
		fake.AssertNothingPushed()
	})

	t.Run("dispatches per-queue when idle", func(t *testing.T) {
		client := tests.New(t)
		ctx := client.Context()
		fake := queuetest.New(client)

		if err := commands.DispatchIdleHeartbeat(ctx); err != nil {
			t.Fatalf("DispatchIdleHeartbeat failed: %v", err)
		}
		fake.AssertPushedTimes[jobs.QueueHeartbeat](2)
		pushed := fake.Pushed[jobs.QueueHeartbeat]()
		if pushed[0].Job.QueueName != queuestatus.QueueMail || pushed[1].Job.QueueName != queuestatus.QueueBackups {
			t.Fatalf("expected mail and backups heartbeats, got %+v", pushed)
		}
	})

	t.Run("skips recently active or paused queues", func(t *testing.T) {
		client := tests.New(t)
		ctx := client.Context()
		fake := queuetest.New(client)

		// Record recent activity on mail; only backups should be dispatched.
		queuestatus.RecordJobActivity(ctx, queuestatus.QueueMail, "app/jobs.SendLoginTokenEmail", "succeeded")
		if err := commands.DispatchIdleHeartbeat(ctx); err != nil {
			t.Fatalf("DispatchIdleHeartbeat failed: %v", err)
		}
		fake.AssertPushedTimes[jobs.QueueHeartbeat](1)
		pushed := fake.Pushed[jobs.QueueHeartbeat]()
		if pushed[0].Job.QueueName != queuestatus.QueueBackups {
			t.Fatalf("expected backups heartbeat only, got %q", pushed[0].Job.QueueName)
		}
	})

	t.Run("skips paused queue while still probing other idle queue", func(t *testing.T) {
		client := tests.New(t)
		ctx := client.Context()
		fake := queuetest.New(client)

		conn, _ := queuestatus.DefaultConnectionAndQueue(ctx)
		if err := queuestatus.Pause(ctx, conn, queuestatus.QueueBackups); err != nil {
			t.Fatalf("Pause failed: %v", err)
		}
		if err := commands.DispatchIdleHeartbeat(ctx); err != nil {
			t.Fatalf("DispatchIdleHeartbeat failed: %v", err)
		}
		fake.AssertPushedTimes[jobs.QueueHeartbeat](1)
		pushed := fake.Pushed[jobs.QueueHeartbeat]()
		if pushed[0].Job.QueueName != queuestatus.QueueMail {
			t.Fatalf("expected mail heartbeat only, got %q", pushed[0].Job.QueueName)
		}
	})
}

func TestQueueTelemetryAggregation(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	// Heartbeat jobs update worker status but do not pollute throughput or recent jobs.
	queuestatus.RecordJobProcessed(ctx, queue.JobProcessed{
		Job: queue.JobInfo{
			ID:         "hb-1",
			Name:       "app/jobs.QueueHeartbeat",
			Connection: "redis",
			Queue:      queuestatus.QueueMail,
			Attempt:    1,
		},
		Outcome:  queue.Succeeded,
		Duration: 2 * time.Millisecond,
	})

	snap, _, err := queuestatus.Inspect(ctx)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if snap.Worker == nil || len(snap.Workers) != 1 {
		t.Fatalf("expected 1 worker after heartbeat, got worker=%v len=%d", snap.Worker, len(snap.Workers))
	}
	if len(snap.RecentJobs) != 0 || snap.Metrics.JobsPastHour != 0 {
		t.Fatalf("expected heartbeat to be excluded from metrics, got recent=%d pastHour=%d", len(snap.RecentJobs), snap.Metrics.JobsPastHour)
	}

	// Normal succeeded job is recorded in recent jobs, throughput, and per-job metrics.
	queuestatus.RecordJobProcessed(ctx, queue.JobProcessed{
		Job: queue.JobInfo{
			ID:         "job-1",
			Name:       "app/jobs.SendLoginTokenEmail",
			Connection: "redis",
			Queue:      queuestatus.QueueMail,
			Attempt:    1,
		},
		Outcome:  queue.Succeeded,
		Duration: 150 * time.Millisecond,
	})

	// Failed job increments FailedPastHour once; subsequent RecordJobActivity does not double-count.
	queuestatus.RecordJobProcessed(ctx, queue.JobProcessed{
		Job: queue.JobInfo{
			ID:         "job-2",
			Name:       "app/jobs.SendLoginTokenEmail",
			Connection: "redis",
			Queue:      queuestatus.QueueMail,
			Attempt:    2,
		},
		Outcome:  queue.Failed,
		Duration: 50 * time.Millisecond,
		Err:      errors.New("smtp timeout"),
	})
	queuestatus.RecordJobActivity(ctx, queuestatus.QueueMail, "app/jobs.SendLoginTokenEmail", "failed")

	snap, _, err = queuestatus.Inspect(ctx)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if len(snap.Metrics.Throughput) != 60 {
		t.Fatalf("expected 60 throughput points, got %d", len(snap.Metrics.Throughput))
	}
	if snap.Metrics.JobsPastHour != 2 || snap.Metrics.FailedPastHour != 1 {
		t.Fatalf("expected 2 processed and 1 failed, got %d / %d", snap.Metrics.JobsPastHour, snap.Metrics.FailedPastHour)
	}
	if len(snap.RecentJobs) != 2 || snap.RecentJobs[0].ID != "job-2" || snap.RecentJobs[0].Error != "smtp timeout" {
		t.Fatalf("unexpected recent jobs: %+v", snap.RecentJobs)
	}
	if len(snap.Metrics.JobMetrics) != 1 || snap.Metrics.JobMetrics[0].AvgRuntimeMs != 100 || snap.Metrics.JobMetrics[0].MaxRuntimeMs != 150 {
		t.Fatalf("unexpected job metrics: %+v", snap.Metrics.JobMetrics)
	}
}
