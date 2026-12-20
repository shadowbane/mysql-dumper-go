package listeners

import (
	"context"

	"go.laravel.com/queue"

	"app/services/queuestatus"
)

func HandleQueueJobProcessed(ctx context.Context, ev queue.JobProcessed) error {
	queuestatus.RecordJobProcessed(ctx, ev)
	return nil
}

func HandleQueueJobFailed(ctx context.Context, ev queue.JobFailed) error {
	queuestatus.RecordJobActivity(ctx, ev.Job.Queue, ev.Job.Name, "failed")
	return nil
}
