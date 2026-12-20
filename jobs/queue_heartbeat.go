package jobs

import (
	"context"
	"time"

	"go.laravel.com/queue"

	"app/services/queuestatus"
)

// QueueHeartbeat is a lightweight probe job dispatched from the admin Queue Status
// page to verify that a queue:work process is actively consuming jobs and measure latency.
type QueueHeartbeat struct {
	RequestedAt time.Time `json:"requested_at"`
}

func (QueueHeartbeat) JobOptions() queue.Options {
	return queue.Options{
		Tries:   1,
		Timeout: 10 * time.Second,
	}
}

func (j QueueHeartbeat) Handle(ctx context.Context) error {
	queuestatus.RecordPing(ctx, j.RequestedAt)
	return nil
}
