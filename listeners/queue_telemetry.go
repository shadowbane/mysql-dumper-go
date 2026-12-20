package listeners

import (
	"context"

	"go.laravel.com/queue"

	"app/services/queuestatus"
)

func HandleQueueJobProcessed(ctx context.Context, ev queue.JobProcessed) error {
	queuestatus.RecordJobActivity(ctx, ev.Job.Name, ev.Outcome.String())
	return nil
}

func HandleQueueJobFailed(ctx context.Context, ev queue.JobFailed) error {
	queuestatus.RecordJobActivity(ctx, ev.Job.Name, "failed")
	return nil
}
