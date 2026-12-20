package jobs

import (
	"context"
	"time"

	"go.laravel.com/queue"

	"app/services/queuestatus"
)

// QueueHeartbeat is a lightweight probe job dispatched from the admin Queue Status
// page or scheduler to verify that a queue:work process is actively consuming jobs.
type QueueHeartbeat struct {
	QueueName   string    `json:"queue_name,omitempty"`
	RequestedAt time.Time `json:"requested_at"`
}

func (j QueueHeartbeat) UniqueID() string {
	if j.QueueName != "" {
		return j.QueueName
	}
	return "default"
}

func (j QueueHeartbeat) JobOptions() queue.Options {
	return queue.Options{
		Queue:     j.QueueName,
		Tries:     1,
		Timeout:   10 * time.Second,
		UniqueFor: 5 * time.Minute,
	}
}

func (j QueueHeartbeat) Handle(ctx context.Context) error {
	queuestatus.RecordPing(ctx, j.QueueName, j.RequestedAt)
	return nil
}
