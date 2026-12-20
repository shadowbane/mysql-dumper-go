package commands

import (
	"context"
	"time"

	"go.laravel.com/queue"
	"go.laravel.com/schedule"

	"app/jobs"
	"app/services/queuestatus"
)

func DispatchIdleHeartbeat(ctx context.Context) error {
	var firstErr error
	for _, qName := range queuestatus.MonitoredQueues() {
		if !queuestatus.ShouldDispatchIdleHeartbeatForQueue(ctx, qName) {
			continue
		}
		if _, err := queue.Dispatch(ctx, jobs.QueueHeartbeat{
			QueueName:   qName,
			RequestedAt: time.Now().UTC(),
		}); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func Schedule(_ context.Context, s *schedule.Schedule) {
	s.Command("backups:dispatch-scheduled").EveryMinute().WithoutOverlapping()
	s.Command("backups:cleanup").DailyAt("02:00").WithoutOverlapping()
	s.Command("backups:reconcile").EveryFifteenMinutes().WithoutOverlapping()
	s.Command("workflow:recover").EveryFiveMinutes().WithoutOverlapping()
	s.Command("workflow:prune").Daily().WithoutOverlapping()
	s.Call("queue:heartbeat", DispatchIdleHeartbeat).EveryFiveMinutes().WithoutOverlapping()
}
