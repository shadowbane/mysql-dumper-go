package backuplogs

import (
	"net/http"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"app/handlers/paginate"
	"app/models"
	"app/policies"
	"app/services"
	"app/services/activitylog"
	"app/services/destinations"
	"app/workflows"
)

type LockForm struct {
	LogID  string `json:"log_id"`
	Locked bool   `json:"locked"`
}

func (f *LockForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.LogID, rule.Required),
	)
}

func Index(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	isAdmin, err := user.CheckAdmin(r)
	if err != nil {
		return web.Fail(err)
	}
	var allowedDS []string
	if !isAdmin {
		allowedDS, err = user.AccessibleDataSourceIDs(r)
		if err != nil {
			return web.Fail(err)
		}
	}

	page, perPage, offset := paginate.Params(r, 15)
	dsFilter := strings.TrimSpace(r.URL.Query().Get("data_source_id"))
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	typeFilter := strings.TrimSpace(r.URL.Query().Get("type"))
	dateFrom := strings.TrimSpace(r.URL.Query().Get("date_from"))
	dateTo := strings.TrimSpace(r.URL.Query().Get("date_to"))
	lockedFilter := strings.TrimSpace(r.URL.Query().Get("locked"))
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

	dsQ := model.Query[models.DataSource]().OrderBy("name")
	if !isAdmin && len(allowedDS) > 0 {
		dsQ = dsQ.WhereIn("id", anySlice(allowedDS))
	}
	var dataSources []models.DataSource
	if isAdmin || len(allowedDS) > 0 {
		dataSources, _ = dsQ.Get(r)
	} else {
		dataSources = []models.DataSource{}
	}

	if !isAdmin && len(allowedDS) == 0 {
		return inertia.Render("backup-logs/index", inertia.Props{
			"backupLogs":  paginate.Build(r, []models.BackupLog{}, 0, page, perPage),
			"dataSources": dataSources,
		})
	}

	q := model.Query[models.BackupLog]()
	if !isAdmin {
		q = q.WhereIn("data_source_id", anySlice(allowedDS))
	}
	if dsFilter != "" {
		q = q.WhereEq("data_source_id", dsFilter)
	}
	if statusFilter != "" {
		q = q.WhereEq("status", statusFilter)
	}
	if typeFilter != "" {
		q = q.WhereRaw("LOWER(`type`) = ?", strings.ToLower(typeFilter))
	}
	if dateFrom != "" {
		q = q.Where("created_at", ">=", normalizeDateBound(dateFrom, "00:00:00"))
	}
	if dateTo != "" {
		q = q.Where("created_at", "<=", normalizeDateBound(dateTo, "23:59:59"))
	}
	if lockedFilter == "1" || strings.EqualFold(lockedFilter, "true") {
		q = q.WhereEq("locked", true)
	} else if lockedFilter == "0" || strings.EqualFold(lockedFilter, "false") {
		q = q.WhereEq("locked", false)
	}

	switch sortBy {
	case "status", "type", "file_size", "started_at", "completed_at", "locked":
	case "data_source":
		sortBy = "data_source_id"
	default:
		sortBy = "created_at"
	}
	if dir == "asc" {
		q = q.OrderBy(sortBy)
	} else {
		q = q.OrderByDesc(sortBy)
	}

	total, err := q.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	logs, err := q.Offset(offset).Limit(perPage).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	dsMap := map[string]models.DataSource{}
	for _, s := range dataSources {
		dsMap[s.ID] = s
	}

	reg := services.From(r).ResolveDestinations(r)
	for i := range logs {
		if ds, ok := dsMap[logs[i].DataSourceID]; ok {
			dsCopy := ds
			logs[i].DataSource = &dsCopy
		}
		files, _ := model.Query[models.File]().
			WhereEq("fileable_type", models.BackupLogMorphType).
			WhereEq("fileable_id", logs[i].ID).
			WhereNull("deleted_at").
			Get(r)
		for j := range files {
			files[j].PopulateComputed()
			if dest, err := reg.FromFile(&files[j]); err == nil {
				files[j].CanDownload = destinations.CanDownload(dest)
			}
		}
		logs[i].Files = files
		logs[i].PopulateComputed()
	}

	return inertia.Render("backup-logs/index", inertia.Props{
		"backupLogs":  paginate.Build(r, logs, int64(total), page, perPage),
		"dataSources": dataSources,
		"filters": map[string]string{
			"data_source_id": dsFilter, "status": statusFilter, "type": typeFilter,
			"date_from": dateFrom, "date_to": dateTo, "locked": lockedFilter,
			"sort": sortBy, "direction": dir,
		},
	})
}

func Show(r *web.Request) *web.Response {
	logRec, err := model.Find[models.BackupLog](r, r.PathValue("backup_log"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize(r, policies.ViewBackupLog(&logRec)); err != nil {
		return web.Fail(err)
	}

	if ds, err := model.Find[models.DataSource](r, logRec.DataSourceID); err == nil {
		logRec.DataSource = &ds
	}
	timelines, _ := model.Query[models.BackupLogTimeline]().
		WhereEq("backup_log_id", logRec.ID).
		OrderBy("created_at").
		OrderBy("id").
		Get(r)
	logRec.Timelines = timelines

	files, _ := model.Query[models.File]().
		WhereEq("fileable_type", models.BackupLogMorphType).
		WhereEq("fileable_id", logRec.ID).
		WhereNull("deleted_at").
		Get(r)
	reg := services.From(r).ResolveDestinations(r)
	for i := range files {
		files[i].PopulateComputed()
		if dest, err := reg.FromFile(&files[i]); err == nil {
			files[i].CanDownload = destinations.CanDownload(dest)
		}
	}
	logRec.Files = files
	logRec.PopulateComputed()

	var wfInfo any
	if runID := logRec.WorkflowRunID(); runID != "" {
		if info, found, err := workflow.Find(r, workflow.RunID(runID)); err == nil && found {
			wfInfo = info
		}
	}

	canLock, _ := auth.Can(r, policies.LockBackupLog(&logRec))
	canUnlock, _ := auth.Can(r, policies.UnlockBackupLog(&logRec))
	canDelete, _ := auth.Can(r, policies.DeleteBackupLog(&logRec))

	return inertia.Render("backup-logs/show", inertia.Props{
		"backupLog": logRec,
		"workflow":  wfInfo,
		"can": map[string]bool{
			"lock":   canLock,
			"unlock": canUnlock,
			"delete": canDelete,
		},
	})
}

func Lock(r *web.Request) *web.Response {
	logRec, err := model.Find[models.BackupLog](r, r.PathValue("backup_log"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[LockForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.LogID != logRec.ID {
		return web.Back().WithError("log_id", "Invalid backup log ID.")
	}

	if form.Locked {
		if err := auth.Authorize(r, policies.LockBackupLog(&logRec)); err != nil {
			return web.Fail(err)
		}
	} else {
		if err := auth.Authorize(r, policies.UnlockBackupLog(&logRec)); err != nil {
			return web.Fail(err)
		}
	}

	logRec.Locked = form.Locked
	logRec.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, &logRec); err != nil {
		return web.Fail(err)
	}

	msg := "Backup unlocked successfully."
	eventName := "unlocked"
	desc := "Unlocked backup log " + logRec.ID
	if form.Locked {
		msg = "Backup locked successfully."
		eventName = "locked"
		desc = "Locked backup log " + logRec.ID
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "backup_log",
		Event:       eventName,
		Description: desc,
		SubjectType: "BackupLog",
		SubjectID:   logRec.ID,
		Properties:  map[string]any{"locked": form.Locked},
	})
	return web.Redirect("/backup-logs/"+logRec.ID).With("success", msg)
}

func Retry(r *web.Request) *web.Response {
	logRec, err := model.Find[models.BackupLog](r, r.PathValue("backup_log"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize(r, policies.ViewBackupLog(&logRec)); err != nil {
		return web.Fail(err)
	}

	if runID := logRec.WorkflowRunID(); runID != "" {
		retried, err := workflow.Retry(r, workflow.RunID(runID))
		if err == nil && retried {
			activitylog.Record(r, activitylog.Entry{
				LogName:     "backup_log",
				Event:       "retried",
				Description: "Resumed backup workflow for " + logRec.ID,
				SubjectType: "BackupLog",
				SubjectID:   logRec.ID,
				Properties:  map[string]any{"workflow_run_id": runID},
			})
			return web.Back().With("success", "Backup workflow resumed from the failed step.")
		}
	}

	// Fallback: start a fresh backup log for the same data source.
	now := time.Now().UTC()
	fresh := models.BackupLog{
		DataSourceID: logRec.DataSourceID,
		Status:       models.StatusPending,
		Type:         models.BackupTypeManual,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := model.Create(r, &fresh); err != nil {
		return web.Fail(err)
	}
	initMeta := db.NewJSON(map[string]any{
		"created_at":     now.Format(time.RFC3339),
		"type":           string(fresh.Type),
		"data_source_id": fresh.DataSourceID,
		"retry_of":       logRec.ID,
	})
	_ = model.Create(r, &models.BackupLogTimeline{
		BackupLogID: fresh.ID,
		Status:      models.StatusPending,
		Metadata:    &initMeta,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if _, err := workflow.StartOnce(r, "backup:"+fresh.ID, workflows.RunBackup{BackupLogID: fresh.ID}); err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "backup_log",
		Event:       "retried",
		Description: "Started retry backup " + fresh.ID + " for " + logRec.ID,
		SubjectType: "BackupLog",
		SubjectID:   fresh.ID,
		Properties:  map[string]any{"retry_of": logRec.ID},
	})
	return web.Redirect("/backup-logs/"+fresh.ID).With("success", "New backup workflow started.")
}

func DownloadFile(r *web.Request) *web.Response {
	logRec, err := model.Find[models.BackupLog](r, r.PathValue("backup_log"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize(r, policies.ViewBackupLog(&logRec)); err != nil {
		return web.Fail(err)
	}
	file, err := model.Find[models.File](r, r.PathValue("file"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if file.FileableID == nil || *file.FileableID != logRec.ID || file.FileableType == nil || *file.FileableType != models.BackupLogMorphType {
		return web.Abort(http.StatusForbidden)
	}
	if file.DeletedAt != nil {
		return web.Abort(http.StatusNotFound)
	}

	dest, err := services.From(r).ResolveDestinations(r).FromFile(&file)
	if err != nil {
		return web.Fail(err)
	}
	if !destinations.CanDownload(dest) {
		return web.Abort(http.StatusForbidden)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "backup_log",
		Event:       "downloaded",
		Description: "Downloaded backup file " + file.Filename,
		SubjectType: "BackupLog",
		SubjectID:   logRec.ID,
		Properties:  map[string]any{"file_id": file.ID, "filename": file.Filename, "disk": file.Disk},
	})
	return dest.Download(r, &file)
}

func DeleteFile(r *web.Request) *web.Response {
	logRec, err := model.Find[models.BackupLog](r, r.PathValue("backup_log"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize(r, policies.DeleteBackupLog(&logRec)); err != nil {
		return web.Fail(err)
	}
	if logRec.Locked {
		return web.Redirect("/backup-logs/"+logRec.ID).With("error", "Backup log is locked and its files cannot be deleted.")
	}
	file, err := model.Find[models.File](r, r.PathValue("file"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if file.FileableID == nil || *file.FileableID != logRec.ID || file.FileableType == nil || *file.FileableType != models.BackupLogMorphType {
		return web.Abort(http.StatusForbidden)
	}
	if file.DeletedAt != nil {
		return web.Redirect("/backup-logs/"+logRec.ID).With("error", "File is already deleted.")
	}

	dest, err := services.From(r).ResolveDestinations(r).FromFile(&file)
	if err != nil {
		return web.Redirect("/backup-logs/"+logRec.ID).With("error", err.Error())
	}
	if err := dest.DeleteFile(r, &file); err != nil {
		return web.Redirect("/backup-logs/"+logRec.ID).With("error", "Failed to delete file: "+err.Error())
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "backup_log",
		Event:       "deleted",
		Description: "Deleted backup file " + file.Filename,
		SubjectType: "BackupLog",
		SubjectID:   logRec.ID,
		Properties:  map[string]any{"file_id": file.ID, "filename": file.Filename, "disk": file.Disk},
	})
	return web.Redirect("/backup-logs/"+logRec.ID).With("success", "Backup file deleted successfully.")
}

func anySlice(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

func normalizeDateBound(raw, defaultTime string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) == 10 {
		return raw + " " + defaultTime
	}
	return strings.Replace(raw, "T", " ", 1)
}
