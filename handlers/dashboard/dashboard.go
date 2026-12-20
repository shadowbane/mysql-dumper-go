package dashboard

import (
	"math"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type sizeAggRow struct {
	FileableID string `db:"fileable_id"`
	MaxSize    int64  `db:"max_size"`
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

	now := time.Now().UTC()
	stats, err := buildStats(r, isAdmin, allowedDS, now)
	if err != nil {
		return web.Fail(err)
	}
	recentBackups, err := getRecentBackups(r, isAdmin, allowedDS)
	if err != nil {
		return web.Fail(err)
	}
	activeSources, err := getActiveDataSources(r, isAdmin, allowedDS)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("dashboard", inertia.Props{
		"stats":             stats,
		"recentBackups":     recentBackups,
		"activeDataSources": activeSources,
	})
}

func buildStats(r *web.Request, isAdmin bool, allowedDS []string, now time.Time) (map[string]any, error) {
	if !isAdmin && len(allowedDS) == 0 {
		return map[string]any{
			"totalDataSources": map[string]any{"count": 0, "comparison": 0},
			"storageUsed":      map[string]any{"count": "0 B", "comparison": 0.0},
			"backupsThisMonth": map[string]any{"count": 0, "comparison": 0.0},
			"recentFailures":   map[string]any{"count": 0},
		}, nil
	}

	dsQ := db.Table("data_sources")
	newDSQ := db.Table("data_sources").Where("created_at", ">=", now.AddDate(0, 0, -7))
	if !isAdmin {
		dsQ = dsQ.WhereIn("id", anySlice(allowedDS))
		newDSQ = newDSQ.WhereIn("id", anySlice(allowedDS))
	}
	totalDS, err := dsQ.Count(r)
	if err != nil {
		return nil, err
	}
	newDS, err := newDSQ.Count(r)
	if err != nil {
		return nil, err
	}

	// Deduplicate storage used by taking MAX(size_bytes) per backup_log_id across destinations.
	curLogQ := db.Table("backup_logs").
		WhereIn("status", []any{string(models.StatusCompleted), string(models.StatusPartiallyFailed)})
	if !isAdmin {
		curLogQ = curLogQ.WhereIn("data_source_id", anySlice(allowedDS))
	}
	curLogIDs, err := curLogQ.Pluck[string](r, "id")
	if err != nil {
		return nil, err
	}
	totalStorage, err := sumMaxFileSizes(r, curLogIDs)
	if err != nil {
		return nil, err
	}

	prevLogQ := db.Table("backup_logs").
		WhereEq("status", string(models.StatusCompleted)).
		Where("created_at", ">=", now.AddDate(0, -2, 0)).
		Where("created_at", "<=", now.AddDate(0, -1, 0))
	if !isAdmin {
		prevLogQ = prevLogQ.WhereIn("data_source_id", anySlice(allowedDS))
	}
	prevLogIDs, err := prevLogQ.Pluck[string](r, "id")
	if err != nil {
		return nil, err
	}
	prevStorage, err := sumMaxFileSizes(r, prevLogIDs)
	if err != nil {
		return nil, err
	}

	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	lastMonthStart := monthStart.AddDate(0, -1, 0)
	lastMonthEnd := monthStart.Add(-time.Nanosecond)

	thisMonthQ := db.Table("backup_logs").Where("created_at", ">=", monthStart)
	lastMonthQ := db.Table("backup_logs").
		Where("created_at", ">=", lastMonthStart).
		Where("created_at", "<=", lastMonthEnd)
	failQ := db.Table("backup_logs").
		WhereEq("status", string(models.StatusFailed)).
		Where("created_at", ">=", now.AddDate(0, 0, -7))
	if !isAdmin {
		thisMonthQ = thisMonthQ.WhereIn("data_source_id", anySlice(allowedDS))
		lastMonthQ = lastMonthQ.WhereIn("data_source_id", anySlice(allowedDS))
		failQ = failQ.WhereIn("data_source_id", anySlice(allowedDS))
	}
	thisMonthCount, err := thisMonthQ.Count(r)
	if err != nil {
		return nil, err
	}
	lastMonthCount, err := lastMonthQ.Count(r)
	if err != nil {
		return nil, err
	}
	recentFailures, err := failQ.Count(r)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"totalDataSources": map[string]any{
			"count":      totalDS,
			"comparison": newDS,
		},
		"storageUsed": map[string]any{
			"count":      models.FormatBytes(totalStorage),
			"comparison": pctChange(totalStorage, prevStorage),
		},
		"backupsThisMonth": map[string]any{
			"count":      thisMonthCount,
			"comparison": pctChange(int64(thisMonthCount), int64(lastMonthCount)),
		},
		"recentFailures": map[string]any{
			"count": recentFailures,
		},
	}, nil
}

func sumMaxFileSizes(r *web.Request, logIDs []string) (int64, error) {
	if len(logIDs) == 0 {
		return 0, nil
	}
	rows, err := db.Table("files").
		SelectRaw("fileable_id, MAX(size_bytes) AS max_size").
		WhereEq("fileable_type", models.BackupLogMorphType).
		WhereIn("fileable_id", anySlice(logIDs)).
		GroupBy("fileable_id").
		Get[sizeAggRow](r)
	if err != nil {
		return 0, err
	}
	var sum int64
	for _, row := range rows {
		sum += row.MaxSize
	}
	return sum, nil
}

func getRecentBackups(r *web.Request, isAdmin bool, allowedDS []string) ([]map[string]any, error) {
	if !isAdmin && len(allowedDS) == 0 {
		return []map[string]any{}, nil
	}
	q := model.Query[models.BackupLog]()
	if !isAdmin {
		q = q.WhereIn("data_source_id", anySlice(allowedDS))
	}
	logs, err := q.OrderByDesc("created_at").Limit(5).Get(r)
	if err != nil {
		return nil, err
	}

	dsIDs := make([]string, 0, len(logs))
	logIDs := make([]string, 0, len(logs))
	for _, l := range logs {
		dsIDs = append(dsIDs, l.DataSourceID)
		logIDs = append(logIDs, l.ID)
	}

	dsMap := map[string]models.DataSource{}
	if len(dsIDs) > 0 {
		sources, _ := model.Query[models.DataSource]().WhereIn("id", anySlice(dsIDs)).Get(r)
		for _, s := range sources {
			dsMap[s.ID] = s
		}
	}

	filesByLog := map[string][]models.File{}
	if len(logIDs) > 0 {
		files, _ := model.Query[models.File]().
			WhereEq("fileable_type", models.BackupLogMorphType).
			WhereIn("fileable_id", anySlice(logIDs)).
			WhereNull("deleted_at").
			Get(r)
		for _, f := range files {
			if f.FileableID != nil {
				filesByLog[*f.FileableID] = append(filesByLog[*f.FileableID], f)
			}
		}
	}

	out := make([]map[string]any, 0, len(logs))
	for i := range logs {
		l := logs[i]
		l.Files = filesByLog[l.ID]
		var dsObj map[string]any
		if ds, ok := dsMap[l.DataSourceID]; ok {
			dsObj = map[string]any{"id": ds.ID, "name": ds.Name}
		}
		out = append(out, map[string]any{
			"id":                l.ID,
			"type":              l.Type,
			"status":            string(l.Status),
			"human_size":        l.ComputeHumanSize(),
			"created_at":        l.CreatedAt,
			"is_file_available": l.ComputeFileAvailable(),
			"data_source":       dsObj,
			"locked":            l.Locked,
		})
	}
	return out, nil
}

func getActiveDataSources(r *web.Request, isAdmin bool, allowedDS []string) ([]map[string]any, error) {
	if !isAdmin && len(allowedDS) == 0 {
		return []map[string]any{}, nil
	}
	q := model.Query[models.DataSource]().WhereEq("is_active", true)
	if !isAdmin {
		q = q.WhereIn("id", anySlice(allowedDS))
	}
	sources, err := q.OrderByDesc("created_at").Limit(5).Get(r)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(sources))
	for _, ds := range sources {
		var latest any
		l, err := model.Query[models.BackupLog]().
			WhereEq("data_source_id", ds.ID).
			OrderByDesc("created_at").
			First(r)
		if err == nil {
			latest = map[string]any{
				"id":             l.ID,
				"status":         string(l.Status),
				"data_source_id": l.DataSourceID,
			}
		}
		out = append(out, map[string]any{
			"id":                ds.ID,
			"name":              ds.Name,
			"host":              ds.Host,
			"latest_backup_log": latest,
		})
	}
	return out, nil
}

func pctChange(current, previous int64) float64 {
	if previous == 0 {
		if current > 0 {
			return 100.0
		}
		return 0.0
	}
	return math.Round((float64(current-previous)/float64(previous))*10000) / 100
}

func anySlice(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}
