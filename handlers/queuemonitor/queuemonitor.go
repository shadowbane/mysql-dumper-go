package queuemonitor

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/queue"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"app/handlers/paginate"
	"app/jobs"
	"app/policies"
	"app/services/activitylog"
	"app/services/queuestatus"
)

type FailedJobRow struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Connection string    `json:"connection"`
	Queue      string    `json:"queue"`
	Error      string    `json:"error"`
	FailedAt   time.Time `json:"failed_at"`
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}

	page, perPage, offset := paginate.Params(r, 15)
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	sortBy := r.URL.Query().Get("sort")
	if sortBy == "" {
		sortBy = r.URL.Query().Get("sort_by")
	}
	dir := strings.ToLower(r.URL.Query().Get("direction"))
	if dir == "" {
		dir = strings.ToLower(r.URL.Query().Get("sort_direction"))
	}
	if dir != "asc" {
		dir = "desc"
	}

	snap, failed, err := queuestatus.Inspect(r)
	if err != nil {
		return web.Fail(err)
	}

	rows := make([]FailedJobRow, 0, len(failed))
	for _, fj := range failed {
		name := fj.Name()
		if name == "" {
			name = "Unknown Job"
		}
		if search != "" &&
			!strings.Contains(strings.ToLower(name), search) &&
			!strings.Contains(strings.ToLower(fj.Error), search) &&
			!strings.Contains(strings.ToLower(string(fj.ID)), search) &&
			!strings.Contains(strings.ToLower(fj.Queue), search) {
			continue
		}
		rows = append(rows, FailedJobRow{
			ID:         string(fj.ID),
			Name:       name,
			Connection: fj.Connection,
			Queue:      fj.Queue,
			Error:      fj.Error,
			FailedAt:   fj.FailedAt.UTC(),
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		var less bool
		switch sortBy {
		case "name":
			less = strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name)
		case "queue":
			less = rows[i].Queue < rows[j].Queue
		default:
			less = rows[i].FailedAt.Before(rows[j].FailedAt)
		}
		if dir == "desc" {
			return !less
		}
		return less
	})

	total := int64(len(rows))
	var paged []FailedJobRow
	if offset < len(rows) {
		end := offset + perPage
		if end > len(rows) {
			end = len(rows)
		}
		paged = rows[offset:end]
	} else {
		paged = []FailedJobRow{}
	}

	return inertia.Render("admin/queue/index", inertia.Props{
		"status":     snap,
		"failedJobs": paginate.Build(r, paged, total, page, perPage),
		"appEnv":     config.From(r).App.Env,
	})
}

func Restart(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	if _, err := queuestatus.SignalRestart(r); err != nil {
		return web.Redirect("/queue").With("error", "Failed to send queue restart signal: "+err.Error())
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "restarted",
		Description: "Sent queue worker restart signal",
	})
	if strings.EqualFold(string(config.From(r).App.Env), "local") {
		return web.Redirect("/queue").With("success", "Restart signal sent. Running queue:work processes will finish their active job and exit — restart local queue:work if not supervised.")
	}
	return web.Redirect("/queue").With("success", "Restart signal sent. Supervisor will respawn queue:work once active jobs complete.")
}

func requestedQueue(r *web.Request) (string, bool, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("queue"))
	if raw == "" {
		return "", false, nil
	}
	if !queuestatus.IsMonitoredQueue(raw) {
		return "", false, fmt.Errorf("unknown queue %q", raw)
	}
	return raw, true, nil
}

func Pause(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	qName, hasQueue, err := requestedQueue(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	conn, _ := queuestatus.DefaultConnectionAndQueue(r)
	if hasQueue {
		if err := queuestatus.Pause(r, conn, qName); err != nil {
			return web.Redirect("/queue").With("error", "Failed to pause queue: "+err.Error())
		}
		activitylog.Record(r, activitylog.Entry{
			LogName:     "queue",
			Event:       "paused",
			Description: "Paused queue " + qName,
			Properties:  map[string]any{"connection": conn, "queue": qName},
		})
		return web.Redirect("/queue").With("success", fmt.Sprintf("Queue %s:%s paused.", conn, qName))
	}
	if err := queuestatus.PauseAll(r); err != nil {
		return web.Redirect("/queue").With("error", "Failed to pause queues: "+err.Error())
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "paused",
		Description: "Paused all queues",
	})
	return web.Redirect("/queue").With("success", "All queues paused.")
}

func Resume(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	qName, hasQueue, err := requestedQueue(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	conn, _ := queuestatus.DefaultConnectionAndQueue(r)
	if hasQueue {
		if err := queuestatus.Resume(r, conn, qName); err != nil {
			return web.Redirect("/queue").With("error", "Failed to resume queue: "+err.Error())
		}
		activitylog.Record(r, activitylog.Entry{
			LogName:     "queue",
			Event:       "resumed",
			Description: "Resumed queue " + qName,
			Properties:  map[string]any{"connection": conn, "queue": qName},
		})
		return web.Redirect("/queue").With("success", fmt.Sprintf("Queue %s:%s resumed.", conn, qName))
	}
	if err := queuestatus.ResumeAll(r, conn); err != nil {
		return web.Redirect("/queue").With("error", "Failed to resume queues: "+err.Error())
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "resumed",
		Description: "Resumed all queues",
	})
	return web.Redirect("/queue").With("success", "All queues resumed.")
}

func Ping(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	qName, hasQueue, err := requestedQueue(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	now := time.Now().UTC()
	if hasQueue {
		if _, err := queue.Dispatch(r, jobs.QueueHeartbeat{QueueName: qName, RequestedAt: now}); err != nil {
			return web.Redirect("/queue").With("error", "Failed to dispatch worker ping: "+err.Error())
		}
		return web.Redirect("/queue").With("success", fmt.Sprintf("Worker heartbeat ping dispatched to %s.", qName))
	}
	for _, target := range queuestatus.MonitoredQueues() {
		if _, err := queue.Dispatch(r, jobs.QueueHeartbeat{QueueName: target, RequestedAt: now}); err != nil {
			return web.Redirect("/queue").With("error", "Failed to dispatch worker ping: "+err.Error())
		}
	}
	return web.Redirect("/queue").With("success", "Worker heartbeat ping dispatched to mail & backups queues.")
}

func RecoverWorkflows(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	n, err := workflow.From(r).Recover(r)
	if err != nil {
		return web.Redirect("/queue").With("error", "Failed to recover workflows: "+err.Error())
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "workflows_recovered",
		Description: fmt.Sprintf("Recovered %d overdue workflow run(s)", n),
		Properties:  map[string]any{"recovered": n},
	})
	return web.Redirect("/queue").With("success", fmt.Sprintf("Recovered %d overdue workflow run(s).", n))
}

func RetryWorkflow(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	id := workflow.RunID(r.PathValue("run"))
	ok, err := workflow.Retry(r, id)
	if err != nil {
		return web.Redirect("/queue").With("error", "Failed to retry workflow: "+err.Error())
	}
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "workflow_retried",
		Description: "Retried workflow run " + string(id),
		SubjectType: "WorkflowRun",
		SubjectID:   string(id),
	})
	return web.Redirect("/queue").With("success", "Workflow run re-queued for retry.")
}

func CancelWorkflow(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	id := workflow.RunID(r.PathValue("run"))
	ok, err := workflow.Cancel(r, id, "cancelled by administrator")
	if err != nil {
		return web.Redirect("/queue").With("error", "Failed to cancel workflow: "+err.Error())
	}
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "workflow_cancelled",
		Description: "Cancelled workflow run " + string(id),
		SubjectType: "WorkflowRun",
		SubjectID:   string(id),
	})
	return web.Redirect("/queue").With("success", "Workflow run cancelled.")
}

func ClearQueue(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	qName, hasQueue, err := requestedQueue(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	conn, _ := queuestatus.DefaultConnectionAndQueue(r)
	q := queue.From(r)
	if hasQueue {
		deleted, err := q.Clear(r, conn, qName)
		if err != nil {
			return web.Redirect("/queue").With("error", "Failed to clear pending jobs: "+err.Error())
		}
		activitylog.Record(r, activitylog.Entry{
			LogName:     "queue",
			Event:       "cleared",
			Description: fmt.Sprintf("Cleared %d pending job(s) from %s", deleted, qName),
			Properties:  map[string]any{"queue": qName, "deleted": deleted},
		})
		return web.Redirect("/queue").With("success", fmt.Sprintf("Cleared %d pending job(s) from %s:%s.", deleted, conn, qName))
	}
	var totalDeleted int64
	for _, target := range queuestatus.MonitoredQueues() {
		deleted, err := q.Clear(r, conn, target)
		if err != nil {
			return web.Redirect("/queue").With("error", "Failed to clear pending jobs: "+err.Error())
		}
		totalDeleted += deleted
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "cleared",
		Description: fmt.Sprintf("Cleared %d pending job(s) across all queues", totalDeleted),
		Properties:  map[string]any{"deleted": totalDeleted},
	})
	return web.Redirect("/queue").With("success", fmt.Sprintf("Cleared %d pending job(s).", totalDeleted))
}

func RetryFailed(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	q := queue.From(r)
	f := q.Failed()
	if f == nil {
		return web.Redirect("/queue").With("error", "Failed jobs store is not configured.")
	}
	id := queue.JobID(r.PathValue("job"))
	job, found, err := f.Find(r, id)
	if err != nil {
		return web.Redirect("/queue").With("error", "Failed to load failed job: "+err.Error())
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}
	if err := q.Retry(r, job); err != nil {
		return web.Redirect("/queue").With("error", "Failed to retry job: "+err.Error())
	}
	_, _ = f.Forget(r, id)
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "failed_job_retried",
		Description: "Retried failed job " + job.Name(),
		SubjectType: "FailedJob",
		SubjectID:   string(id),
	})
	return web.Redirect("/queue").With("success", fmt.Sprintf("Re-dispatched failed job %s.", job.Name()))
}

func RetryAllFailed(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	q := queue.From(r)
	f := q.Failed()
	if f == nil {
		return web.Redirect("/queue").With("error", "Failed jobs store is not configured.")
	}
	all, err := f.All(r)
	if err != nil {
		return web.Redirect("/queue").With("error", "Failed to list failed jobs: "+err.Error())
	}
	retried := 0
	for _, job := range all {
		if err := q.Retry(r, job); err == nil {
			_, _ = f.Forget(r, job.ID)
			retried++
		}
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "failed_jobs_retried_all",
		Description: fmt.Sprintf("Retried %d failed job(s)", retried),
		Properties:  map[string]any{"retried": retried},
	})
	return web.Redirect("/queue").With("success", fmt.Sprintf("Re-dispatched %d failed job(s).", retried))
}

func ForgetFailed(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	f := queue.From(r).Failed()
	if f == nil {
		return web.Redirect("/queue").With("error", "Failed jobs store is not configured.")
	}
	id := queue.JobID(r.PathValue("job"))
	deleted, err := f.Forget(r, id)
	if err != nil {
		return web.Redirect("/queue").With("error", "Failed to remove failed job: "+err.Error())
	}
	if !deleted {
		return web.Abort(http.StatusNotFound)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "failed_job_forgotten",
		Description: "Forgot failed job " + string(id),
		SubjectType: "FailedJob",
		SubjectID:   string(id),
	})
	return web.Redirect("/queue").With("success", "Failed job removed.")
}

func FlushFailed(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageQueue()); err != nil {
		return web.Fail(err)
	}
	f := queue.From(r).Failed()
	if f == nil {
		return web.Redirect("/queue").With("error", "Failed jobs store is not configured.")
	}
	count, err := f.Flush(r, time.Time{})
	if err != nil {
		return web.Redirect("/queue").With("error", "Failed to flush failed jobs: "+err.Error())
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "queue",
		Event:       "failed_jobs_flushed",
		Description: fmt.Sprintf("Flushed %d failed job(s)", count),
		Properties:  map[string]any{"count": count},
	})
	return web.Redirect("/queue").With("success", fmt.Sprintf("Flushed %d failed job(s).", count))
}
