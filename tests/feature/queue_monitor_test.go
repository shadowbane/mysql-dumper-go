package feature_test

import (
	"testing"

	"go.laravel.com/cache"

	"app/services/queuestatus"
	"app/tests"
)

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

	// 2. Admin can inspect queue status.
	adminClient := client.ActingAs(&admin)
	adminClient.Get("/queue").
		AssertOK().
		AssertInertia("admin/queue/index").
		AssertProp("status.connection_ok", true).
		AssertProp("status.paused", false)

	// 3. Ping dispatches QueueHeartbeat job (sync in test) and updates worker heartbeat.
	adminClient.PostJSON("/queue/ping", map[string]any{}).
		AssertRedirect("/queue")

	hb, ok, err := cache.Get[queuestatus.WorkerHeartbeat](ctx, queuestatus.HeartbeatCacheKey)
	if err != nil || !ok || hb.PID == 0 {
		t.Fatalf("expected worker heartbeat after ping, got ok=%v hb=%+v err=%v", ok, hb, err)
	}

	// 4. Pause & Resume update laravel:queue-paused:<conn>:<queue> cache signal.
	adminClient.PostJSON("/queue/pause", map[string]any{}).
		AssertRedirect("/queue")
	adminClient.Get("/queue").
		AssertOK().
		AssertProp("status.paused", true)

	adminClient.PostJSON("/queue/resume", map[string]any{}).
		AssertRedirect("/queue")
	adminClient.Get("/queue").
		AssertOK().
		AssertProp("status.paused", false)

	// 5. Restart Workers writes laravel:queue-restart signal checked by queue:work.
	adminClient.PostJSON("/queue/restart", map[string]any{}).
		AssertRedirect("/queue")
	ts, ok, err := cache.Get[string](ctx, queuestatus.RestartCacheKey)
	if err != nil || !ok || ts == "" {
		t.Fatalf("expected laravel:queue-restart cache timestamp, got ok=%v ts=%q err=%v", ok, ts, err)
	}

	// 6. Recover workflows endpoint succeeds cleanly.
	adminClient.PostJSON("/queue/recover-workflows", map[string]any{}).
		AssertRedirect("/queue")
}
