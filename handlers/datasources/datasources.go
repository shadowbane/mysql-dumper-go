package datasources

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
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
	"app/services/activitylog"
	"app/services/dumper"
	"app/workflows"
)

type StoreForm struct {
	Name          string   `json:"name"`
	Host          string   `json:"host"`
	Port          int      `json:"port"`
	Database      string   `json:"database"`
	Username      string   `json:"username"`
	Password      string   `json:"password"`
	IsActive      bool     `json:"is_active"`
	SkippedTables []string `json:"skipped_tables"`
	StructureOnly []string `json:"structure_only"`
}

func (f *StoreForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Host, rule.Required, rule.Max(255)),
		rule.Field(&f.Port, rule.Required, rule.Min(1), rule.Max(65535)),
		rule.Field(&f.Database, rule.Required, rule.Max(255)),
		rule.Field(&f.Username, rule.Required, rule.Max(255)),
		rule.Field(&f.Password, rule.Required),
	)
}

type UpdateForm struct {
	Name          string   `json:"name"`
	Host          string   `json:"host"`
	Port          int      `json:"port"`
	Database      string   `json:"database"`
	Username      string   `json:"username"`
	Password      string   `json:"password"`
	IsActive      bool     `json:"is_active"`
	SkippedTables []string `json:"skipped_tables"`
	StructureOnly []string `json:"structure_only"`
}

func (f *UpdateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Host, rule.Required, rule.Max(255)),
		rule.Field(&f.Port, rule.Required, rule.Min(1), rule.Max(65535)),
		rule.Field(&f.Database, rule.Required, rule.Max(255)),
		rule.Field(&f.Username, rule.Required, rule.Max(255)),
	)
}

type TestConnForm struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (f *TestConnForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Host, rule.Required),
		rule.Field(&f.Port, rule.Required, rule.Min(1), rule.Max(65535)),
		rule.Field(&f.Database, rule.Required),
		rule.Field(&f.Username, rule.Required),
		rule.Field(&f.Password, rule.Required),
	)
}

func Index(r *web.Request) *web.Response {
	user, _ := models.CurrentUser(r)
	isAdmin, err := user.CheckAdmin(r)
	if err != nil {
		return web.Fail(err)
	}

	var allowedIDs []string
	if !isAdmin {
		allowedIDs, err = user.AccessibleDataSourceIDs(r)
		if err != nil {
			return web.Fail(err)
		}
	}

	page, perPage, offset := paginate.Params(r, 15)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	isActiveParam := strings.TrimSpace(r.URL.Query().Get("is_active"))
	backupStatus := strings.TrimSpace(r.URL.Query().Get("backup_status"))
	sortBy := r.URL.Query().Get("sort_by")
	if sortBy == "" {
		sortBy = r.URL.Query().Get("sort")
	}
	sortDir := strings.ToLower(r.URL.Query().Get("sort_direction"))
	if sortDir == "" {
		sortDir = strings.ToLower(r.URL.Query().Get("direction"))
	}
	if sortDir != "desc" {
		sortDir = "asc"
	}

	q := model.Query[models.DataSource]()
	if !isAdmin {
		if len(allowedIDs) == 0 {
			return inertia.Render("data-sources/index", inertia.Props{
				"dataSources": paginate.Build(r, []models.DataSource{}, 0, page, perPage),
				"filters": map[string]string{
					"search": search, "is_active": isActiveParam, "backup_status": backupStatus,
					"sort_by": sortBy, "sort_direction": sortDir,
				},
			})
		}
		q = q.WhereIn("id", anySlice(allowedIDs))
	}

	if search != "" {
		like := "%" + search + "%"
		q = q.WhereGroup(func(g *model.Builder[models.DataSource]) *model.Builder[models.DataSource] {
			return g.Where("name", "like", like).
				OrWhere("host", "like", like).
				OrWhere("database", "like", like).
				OrWhere("username", "like", like)
		})
	}
	if isActiveParam == "1" || strings.EqualFold(isActiveParam, "true") {
		q = q.WhereEq("is_active", true)
	} else if isActiveParam == "0" || strings.EqualFold(isActiveParam, "false") {
		q = q.WhereEq("is_active", false)
	}

	allRows, err := q.OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	filtered := make([]models.DataSource, 0, len(allRows))
	now := time.Now().UTC()
	for i := range allRows {
		ds := allRows[i]
		latest, lerr := model.Query[models.BackupLog]().
			WhereEq("data_source_id", ds.ID).
			OrderByDesc("created_at").
			First(r)
		if lerr == nil {
			ds.LatestBackupLog = &latest
			ds.IsBackupHealthy = latest.IsHealthy()
		}

		if backupStatus != "" && !matchesBackupStatus(ds.LatestBackupLog, backupStatus, now) {
			continue
		}
		filtered = append(filtered, ds)
	}

	sortDataSources(filtered, sortBy, sortDir)

	total := int64(len(filtered))
	var paged []models.DataSource
	if offset < len(filtered) {
		end := offset + perPage
		if end > len(filtered) {
			end = len(filtered)
		}
		paged = filtered[offset:end]
	}

	return inertia.Render("data-sources/index", inertia.Props{
		"dataSources": paginate.Build(r, paged, total, page, perPage),
		"filters": map[string]string{
			"search": search, "is_active": isActiveParam, "backup_status": backupStatus,
			"sort_by": sortBy, "sort_direction": sortDir,
		},
	})
}

func Create(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDataSources()); err != nil {
		return web.Fail(err)
	}
	return inertia.Render("data-sources/create")
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageDataSources()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[StoreForm]()
	if err != nil {
		return web.Fail(err)
	}

	now := time.Now().UTC()
	skipped := models.FlexStringList(form.SkippedTables)
	structOnly := models.FlexStringList(form.StructureOnly)
	ds := models.DataSource{
		Name:          strings.TrimSpace(form.Name),
		Host:          strings.TrimSpace(form.Host),
		Port:          form.Port,
		Database:      strings.TrimSpace(form.Database),
		Username:      strings.TrimSpace(form.Username),
		Password:      crypt.NewEncrypted(form.Password),
		IsActive:      form.IsActive,
		SkippedTables: &skipped,
		StructureOnly: &structOnly,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := model.Create(r, &ds); err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "data_source",
		Event:       "created",
		Description: "Created data source " + ds.Name,
		SubjectType: "DataSource",
		SubjectID:   ds.ID,
		Properties:  map[string]any{"name": ds.Name, "host": ds.Host, "database": ds.Database},
	})
	return web.Redirect("/data-sources").With("success", "Data source created successfully.")
}

func Edit(r *web.Request) *web.Response {
	ds, err := model.Find[models.DataSource](r, r.PathValue("data_source"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize(r, policies.ManageDataSources()); err != nil {
		return web.Fail(err)
	}
	return inertia.Render("data-sources/edit", inertia.Props{
		"dataSource": ds,
	})
}

func Update(r *web.Request) *web.Response {
	ds, err := model.Find[models.DataSource](r, r.PathValue("data_source"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize(r, policies.ManageDataSources()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[UpdateForm]()
	if err != nil {
		return web.Fail(err)
	}

	skipped := models.FlexStringList(form.SkippedTables)
	structOnly := models.FlexStringList(form.StructureOnly)
	ds.Name = strings.TrimSpace(form.Name)
	ds.Host = strings.TrimSpace(form.Host)
	ds.Port = form.Port
	ds.Database = strings.TrimSpace(form.Database)
	ds.Username = strings.TrimSpace(form.Username)
	if form.Password != "" {
		ds.Password = crypt.NewEncrypted(form.Password)
	}
	ds.IsActive = form.IsActive
	ds.SkippedTables = &skipped
	ds.StructureOnly = &structOnly
	ds.UpdatedAt = time.Now().UTC()

	if err := model.Save(r, &ds); err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "data_source",
		Event:       "updated",
		Description: "Updated data source " + ds.Name,
		SubjectType: "DataSource",
		SubjectID:   ds.ID,
		Properties:  map[string]any{"name": ds.Name, "host": ds.Host, "database": ds.Database, "is_active": ds.IsActive},
	})
	return web.Redirect("/data-sources").With("success", "Data source updated successfully.")
}

func Destroy(r *web.Request) *web.Response {
	ds, err := model.Find[models.DataSource](r, r.PathValue("data_source"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize(r, policies.ManageDataSources()); err != nil {
		return web.Fail(err)
	}
	logCount, err := db.Table("backup_logs").WhereEq("data_source_id", ds.ID).Count(r)
	if err != nil {
		slog.ErrorContext(r, "failed to check backup logs before deleting data source", "data_source_id", ds.ID, "error", err)
		return web.Redirect("/data-sources").With("warning", "Unable to delete this data source right now. Please try again.")
	}
	if logCount > 0 {
		return web.Redirect("/data-sources").With("warning", "This data source cannot be deleted because it has existing backup logs. Deactivate it instead.")
	}
	if err := model.Delete(r, &ds); err != nil {
		slog.ErrorContext(r, "failed to delete data source", "data_source_id", ds.ID, "error", err)
		return web.Redirect("/data-sources").With("warning", "This data source cannot be deleted because it is still referenced by existing records.")
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "data_source",
		Event:       "deleted",
		Description: "Deleted data source " + ds.Name,
		SubjectType: "DataSource",
		SubjectID:   ds.ID,
		Properties:  map[string]any{"name": ds.Name, "database": ds.Database},
	})
	return web.Redirect("/data-sources").With("success", "Data source deleted successfully.")
}

func TestConnection(r *web.Request) *web.Response {
	ds, err := model.Find[models.DataSource](r, r.PathValue("data_source"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize(r, policies.ViewDataSource(ds.ID)); err != nil {
		return web.Fail(err)
	}

	ctx, cancel := context.WithTimeout(r, 15*time.Second)
	defer cancel()
	if err := dumper.TestConnection(ctx, dumper.ConnectionSpec{
		Host:     ds.Host,
		Port:     ds.Port,
		Database: ds.Database,
		Username: ds.Username,
		Password: ds.Password.Value,
	}); err != nil {
		return web.JSON(map[string]any{"success": false, "message": err.Error()}).WithStatus(http.StatusInternalServerError)
	}
	return web.JSON(map[string]any{"success": true, "message": "Connection successful."})
}

func TestConnectionData(r *web.Request) *web.Response {
	form, err := r.Validate[TestConnForm]()
	if err != nil {
		return web.Fail(err)
	}
	ctx, cancel := context.WithTimeout(r, 15*time.Second)
	defer cancel()
	if err := dumper.TestConnection(ctx, dumper.ConnectionSpec{
		Host:     strings.TrimSpace(form.Host),
		Port:     form.Port,
		Database: strings.TrimSpace(form.Database),
		Username: strings.TrimSpace(form.Username),
		Password: form.Password,
	}); err != nil {
		return web.JSON(map[string]any{"success": false, "message": err.Error()}).WithStatus(http.StatusInternalServerError)
	}
	return web.JSON(map[string]any{"success": true, "message": "Connection successful."})
}

func BackupSingle(r *web.Request) *web.Response {
	ds, err := model.Find[models.DataSource](r, r.PathValue("data_source"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := auth.Authorize(r, policies.ViewDataSource(ds.ID)); err != nil {
		return web.Fail(err)
	}

	running, err := model.Query[models.BackupLog]().
		WhereEq("data_source_id", ds.ID).
		WhereIn("status", []any{string(models.StatusPending), string(models.StatusRunning)}).
		Exists(r)
	if err != nil {
		return web.JSON(map[string]any{"success": false, "message": err.Error()}).WithStatus(http.StatusInternalServerError)
	}
	if running {
		return web.JSON(map[string]any{
			"success": false,
			"message": "A backup is already running for this data source.",
		}).WithStatus(http.StatusConflict)
	}

	now := time.Now().UTC()
	logRec := models.BackupLog{
		DataSourceID: ds.ID,
		Status:       models.StatusPending,
		Type:         models.BackupTypeManual,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := model.Create(r, &logRec); err != nil {
		return web.JSON(map[string]any{"success": false, "message": "Failed to initiate backup: " + err.Error()}).WithStatus(http.StatusInternalServerError)
	}

	initMeta := db.NewJSON(map[string]any{
		"created_at":     now.Format(time.RFC3339),
		"type":           string(logRec.Type),
		"data_source_id": ds.ID,
	})
	_ = model.Create(r, &models.BackupLogTimeline{
		BackupLogID: logRec.ID,
		Status:      models.StatusPending,
		Metadata:    &initMeta,
		CreatedAt:   now,
		UpdatedAt:   now,
	})

	if _, err := workflow.StartOnce(r, "backup:"+logRec.ID, workflows.RunBackup{BackupLogID: logRec.ID}); err != nil {
		return web.JSON(map[string]any{"success": false, "message": "Failed to dispatch workflow: " + err.Error()}).WithStatus(http.StatusInternalServerError)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "backup_log",
		Event:       "triggered",
		Description: "Triggered manual backup for " + ds.Name,
		SubjectType: "BackupLog",
		SubjectID:   logRec.ID,
		Properties:  map[string]any{"data_source_id": ds.ID, "data_source_name": ds.Name},
	})

	return web.JSON(map[string]any{
		"success":       true,
		"backup_log_id": logRec.ID,
		"message":       "Backup process has been initiated successfully.",
	})
}

func matchesBackupStatus(latest *models.BackupLog, filter string, now time.Time) bool {
	cutoff := now.Add(-24 * time.Hour)
	switch filter {
	case "healthy":
		return latest != nil && latest.Status == models.StatusCompleted && latest.CompletedAt != nil && !latest.CompletedAt.Before(cutoff)
	case "stale":
		return latest != nil && latest.Status == models.StatusCompleted && latest.CompletedAt != nil && latest.CompletedAt.Before(cutoff)
	case "failed":
		return latest != nil && latest.Status == models.StatusFailed
	case "none":
		return latest == nil
	default:
		return true
	}
}

func sortDataSources(list []models.DataSource, sortBy, dir string) {
	desc := dir == "desc"
	cmp := func(a, b models.DataSource) int {
		switch sortBy {
		case "host":
			return strings.Compare(strings.ToLower(a.Host), strings.ToLower(b.Host))
		case "database":
			return strings.Compare(strings.ToLower(a.Database), strings.ToLower(b.Database))
		case "is_active":
			if a.IsActive == b.IsActive {
				return 0
			}
			if a.IsActive {
				return 1
			}
			return -1
		case "backup_status":
			ra := statusRank(a.LatestBackupLog)
			rb := statusRank(b.LatestBackupLog)
			if ra < rb {
				return -1
			}
			if ra > rb {
				return 1
			}
			return 0
		default:
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		}
	}
	for i := 1; i < len(list); i++ {
		for j := i; j > 0; j-- {
			c := cmp(list[j-1], list[j])
			if (!desc && c <= 0) || (desc && c >= 0) {
				break
			}
			list[j-1], list[j] = list[j], list[j-1]
		}
	}
}

func statusRank(latest *models.BackupLog) int {
	if latest == nil {
		return 5
	}
	cutoff := time.Now().UTC().Add(-24 * time.Hour)
	switch {
	case latest.Status == models.StatusCompleted && latest.CompletedAt != nil && !latest.CompletedAt.Before(cutoff):
		return 1
	case latest.Status == models.StatusCompleted:
		return 2
	case latest.Status == models.StatusRunning:
		return 3
	case latest.Status == models.StatusFailed:
		return 4
	default:
		return 5
	}
}

func anySlice(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}
