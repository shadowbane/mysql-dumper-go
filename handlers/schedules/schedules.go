package schedules

import (
	"context"
	"log/slog"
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

	"app/handlers/paginate"
	"app/models"
	"app/policies"
	"app/services/activitylog"
)

type ScheduleForm struct {
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Hour          int      `json:"hour"`
	Minute        int      `json:"minute"`
	DaysOfWeek    []int    `json:"days_of_week"`
	IsActive      bool     `json:"is_active"`
	DataSourceIDs []string `json:"data_source_ids"`
}

func (f *ScheduleForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Hour, rule.Min(0), rule.Max(23)),
		rule.Field(&f.Minute, rule.Min(0), rule.Max(59)),
		rule.Field(&f.DaysOfWeek, rule.Required, rule.Min(1)),
		rule.Field(&f.DataSourceIDs, rule.Required, rule.Min(1)),
	)
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSchedules()); err != nil {
		return web.Fail(err)
	}

	page, perPage, offset := paginate.Params(r, 15)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	isActive := strings.TrimSpace(r.URL.Query().Get("is_active"))
	dsFilter := strings.TrimSpace(r.URL.Query().Get("data_source_id"))
	sortBy := r.URL.Query().Get("sort")
	if sortBy == "" {
		sortBy = r.URL.Query().Get("sort_by")
	}
	dir := strings.ToLower(r.URL.Query().Get("direction"))
	if dir == "" {
		dir = strings.ToLower(r.URL.Query().Get("sort_direction"))
	}
	if dir != "desc" {
		dir = "asc"
	}

	q := model.Query[models.Schedule]()
	if search != "" {
		like := "%" + search + "%"
		q = q.WhereGroup(func(g *model.Builder[models.Schedule]) *model.Builder[models.Schedule] {
			return g.Where("name", "like", like).OrWhere("description", "like", like)
		})
	}
	if isActive == "1" || strings.EqualFold(isActive, "true") {
		q = q.WhereEq("is_active", true)
	} else if isActive == "0" || strings.EqualFold(isActive, "false") {
		q = q.WhereEq("is_active", false)
	}
	if dsFilter != "" {
		ids, _ := db.Table("schedule_data_sources").WhereEq("data_source_id", dsFilter).Pluck[string](r, "schedule_id")
		if len(ids) == 0 {
			dataSources, _ := model.Query[models.DataSource]().WhereEq("is_active", true).OrderBy("name").Get(r)
			return inertia.Render("schedules/index", inertia.Props{
				"schedules":   paginate.Build(r, []models.Schedule{}, 0, page, perPage),
				"dataSources": dataSources,
			})
		}
		q = q.WhereIn("id", anySlice(ids))
	}

	switch sortBy {
	case "hour", "minute", "is_active", "created_at", "last_run_at":
	default:
		sortBy = "name"
	}
	if dir == "desc" {
		q = q.OrderByDesc(sortBy)
	} else {
		q = q.OrderBy(sortBy)
	}

	total, err := q.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	items, err := q.Offset(offset).Limit(perPage).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	now := time.Now().UTC()
	for i := range items {
		_ = loadScheduleDataSources(r, &items[i])
		items[i].PopulateComputed(now)
	}

	dataSources, _ := model.Query[models.DataSource]().WhereEq("is_active", true).OrderBy("name").Get(r)

	return inertia.Render("schedules/index", inertia.Props{
		"schedules":   paginate.Build(r, items, int64(total), page, perPage),
		"dataSources": dataSources,
		"filters": map[string]string{
			"search": search, "is_active": isActive, "data_source_id": dsFilter,
			"sort": sortBy, "direction": dir,
		},
	})
}

func Create(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSchedules()); err != nil {
		return web.Fail(err)
	}
	dataSources, _ := model.Query[models.DataSource]().WhereEq("is_active", true).OrderBy("name").Get(r)
	return inertia.Render("schedules/create", inertia.Props{
		"dataSources": dataSources,
	})
}

func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSchedules()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ScheduleForm]()
	if err != nil {
		return web.Fail(err)
	}

	now := time.Now().UTC()
	var desc *string
	if strings.TrimSpace(form.Description) != "" {
		d := strings.TrimSpace(form.Description)
		desc = &d
	}
	sched := models.Schedule{
		Name:        strings.TrimSpace(form.Name),
		Description: desc,
		Hour:        form.Hour,
		Minute:      form.Minute,
		DaysOfWeek:  db.NewJSON(form.DaysOfWeek),
		IsActive:    form.IsActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	err = db.Transaction(r, func(tx context.Context) error {
		if err := model.Create(tx, &sched); err != nil {
			return err
		}
		return syncDataSources(tx, sched.ID, form.DataSourceIDs, now)
	})
	if err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "schedule",
		Event:       "created",
		Description: "Created schedule " + sched.Name,
		SubjectType: "Schedule",
		SubjectID:   sched.ID,
		Properties:  map[string]any{"name": sched.Name, "is_active": sched.IsActive, "data_source_ids": form.DataSourceIDs},
	})
	return web.Redirect("/schedules").With("success", "Schedule created successfully.")
}

func Show(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSchedules()); err != nil {
		return web.Fail(err)
	}
	sched, err := model.Find[models.Schedule](r, r.PathValue("schedule"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	_ = loadScheduleDataSources(r, &sched)
	sched.PopulateComputed(time.Now().UTC())

	logs, _ := model.Query[models.BackupLog]().
		WhereEq("schedule_id", sched.ID).
		OrderByDesc("created_at").
		Limit(10).
		Get(r)
	for i := range logs {
		if ds, err := model.Find[models.DataSource](r, logs[i].DataSourceID); err == nil {
			logs[i].DataSource = &ds
		}
		logs[i].PopulateComputed()
	}
	sched.BackupLogs = logs

	return inertia.Render("schedules/show", inertia.Props{
		"schedule": sched,
	})
}

func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSchedules()); err != nil {
		return web.Fail(err)
	}
	sched, err := model.Find[models.Schedule](r, r.PathValue("schedule"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	_ = loadScheduleDataSources(r, &sched)
	sched.PopulateComputed(time.Now().UTC())
	dataSources, _ := model.Query[models.DataSource]().WhereEq("is_active", true).OrderBy("name").Get(r)

	return inertia.Render("schedules/edit", inertia.Props{
		"schedule":    sched,
		"dataSources": dataSources,
	})
}

func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSchedules()); err != nil {
		return web.Fail(err)
	}
	sched, err := model.Find[models.Schedule](r, r.PathValue("schedule"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[ScheduleForm]()
	if err != nil {
		return web.Fail(err)
	}

	now := time.Now().UTC()
	var desc *string
	if strings.TrimSpace(form.Description) != "" {
		d := strings.TrimSpace(form.Description)
		desc = &d
	}
	sched.Name = strings.TrimSpace(form.Name)
	sched.Description = desc
	sched.Hour = form.Hour
	sched.Minute = form.Minute
	sched.DaysOfWeek = db.NewJSON(form.DaysOfWeek)
	sched.IsActive = form.IsActive
	sched.UpdatedAt = now

	err = db.Transaction(r, func(tx context.Context) error {
		if err := model.Save(tx, &sched); err != nil {
			return err
		}
		return syncDataSources(tx, sched.ID, form.DataSourceIDs, now)
	})
	if err != nil {
		return web.Fail(err)
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "schedule",
		Event:       "updated",
		Description: "Updated schedule " + sched.Name,
		SubjectType: "Schedule",
		SubjectID:   sched.ID,
		Properties:  map[string]any{"name": sched.Name, "is_active": sched.IsActive, "data_source_ids": form.DataSourceIDs},
	})
	return web.Redirect("/schedules").With("success", "Schedule updated successfully.")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSchedules()); err != nil {
		return web.Fail(err)
	}
	sched, err := model.Find[models.Schedule](r, r.PathValue("schedule"))
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := model.Delete(r, &sched); err != nil {
		slog.ErrorContext(r, "failed to delete schedule", "schedule_id", sched.ID, "error", err)
		return web.Redirect("/schedules").With("warning", "This schedule cannot be deleted because it is still referenced by existing records.")
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "schedule",
		Event:       "deleted",
		Description: "Deleted schedule " + sched.Name,
		SubjectType: "Schedule",
		SubjectID:   sched.ID,
		Properties:  map[string]any{"name": sched.Name},
	})
	return web.Redirect("/schedules").With("success", "Schedule deleted successfully.")
}

func loadScheduleDataSources(ctx context.Context, sched *models.Schedule) error {
	dsIDs, err := db.Table("schedule_data_sources").
		WhereEq("schedule_id", sched.ID).
		Pluck[string](ctx, "data_source_id")
	if err != nil {
		return err
	}
	if len(dsIDs) == 0 {
		sched.DataSources = []models.DataSource{}
		return nil
	}
	sources, err := model.Query[models.DataSource]().WhereIn("id", anySlice(dsIDs)).OrderBy("name").Get(ctx)
	if err != nil {
		return err
	}
	sched.DataSources = sources
	return nil
}

func syncDataSources(ctx context.Context, scheduleID string, dsIDs []string, now time.Time) error {
	if _, err := db.Table("schedule_data_sources").WhereEq("schedule_id", scheduleID).Delete(ctx); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, id := range dsIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if err := db.Table("schedule_data_sources").Insert(ctx, db.Values{
			"schedule_id":    scheduleID,
			"data_source_id": id,
			"created_at":     now,
			"updated_at":     now,
		}); err != nil {
			return err
		}
	}
	return nil
}

func anySlice(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}
