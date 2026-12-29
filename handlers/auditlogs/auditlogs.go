package auditlogs

import (
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/handlers/paginate"
	"app/models"
	"app/policies"
)

type UserOption struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewAuditLogs()); err != nil {
		return web.Fail(err)
	}

	page, perPage, offset := paginate.Params(r, 25)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	userFilter := strings.TrimSpace(r.URL.Query().Get("user"))
	logNameFilter := strings.TrimSpace(r.URL.Query().Get("log_name"))
	eventFilter := strings.TrimSpace(r.URL.Query().Get("event"))
	dateFrom := strings.TrimSpace(r.URL.Query().Get("date_from"))
	if dateFrom == "" {
		dateFrom = strings.TrimSpace(r.URL.Query().Get("created_at_from"))
	}
	dateTo := strings.TrimSpace(r.URL.Query().Get("date_to"))
	if dateTo == "" {
		dateTo = strings.TrimSpace(r.URL.Query().Get("created_at_to"))
	}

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

	q := model.Query[models.ActivityLog]()
	if search != "" {
		like := "%" + search + "%"
		q = q.WhereGroup(func(g *model.Builder[models.ActivityLog]) *model.Builder[models.ActivityLog] {
			return g.Where("description", "like", like).
				OrWhere("ip", "like", like).
				OrWhere("subject_type", "like", like).
				OrWhere("subject_id", "like", like).
				OrWhere("event", "like", like)
		})
	}

	var selectedUser *UserOption
	if userFilter != "" {
		parts := splitCSV(userFilter)
		if len(parts) > 0 {
			q = q.WhereEq("causer_type", "User").WhereIn("causer_id", anySlice(parts))
			if len(parts) == 1 {
				if uid, err := strconv.ParseInt(parts[0], 10, 64); err == nil {
					if u, err := model.Find[models.User](r, uid); err == nil {
						selectedUser = &UserOption{ID: u.ID, Name: u.Name, Email: u.Email}
					}
				}
			}
		}
	}

	if logNameFilter != "" {
		if parts := splitCSV(logNameFilter); len(parts) > 0 {
			q = q.WhereIn("log_name", anySlice(parts))
		}
	}
	if eventFilter != "" {
		if parts := splitCSV(eventFilter); len(parts) > 0 {
			q = q.WhereIn("event", anySlice(parts))
		}
	}
	if dateFrom != "" {
		q = q.Where("created_at", ">=", normalizeDateBound(dateFrom, "00:00:00"))
	}
	if dateTo != "" {
		q = q.Where("created_at", "<=", normalizeDateBound(dateTo, "23:59:59"))
	}

	switch sortBy {
	case "log_name", "event", "ip", "created_at":
	default:
		sortBy = "created_at"
	}
	if dir == "asc" {
		q = q.OrderBy(sortBy).OrderBy("id")
	} else {
		q = q.OrderByDesc(sortBy).OrderByDesc("id")
	}

	total, err := q.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := q.Offset(offset).Limit(perPage).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	attachCausers(r, rows)

	allUsers, _ := model.Query[models.User]().OrderBy("name").Get(r)
	userOptions := make([]UserOption, 0, len(allUsers))
	for _, u := range allUsers {
		userOptions = append(userOptions, UserOption{ID: u.ID, Name: u.Name, Email: u.Email})
	}

	logNames, _ := db.Table("activity_log").WhereNotNull("log_name").Distinct().OrderBy("log_name").Pluck[string](r, "log_name")
	events, _ := db.Table("activity_log").WhereNotNull("event").Distinct().OrderBy("event").Pluck[string](r, "event")

	return inertia.Render("admin/audit-logs/index", inertia.Props{
		"activities":   paginate.Build(r, rows, int64(total), page, perPage),
		"users":        userOptions,
		"logNames":     logNames,
		"events":       events,
		"selectedUser": selectedUser,
		"filters": map[string]string{
			"search":         search,
			"user":           userFilter,
			"log_name":       logNameFilter,
			"event":          eventFilter,
			"date_from":      dateFrom,
			"date_to":        dateTo,
			"sort_by":        sortBy,
			"sort_direction": dir,
		},
	})
}

func attachCausers(r *web.Request, rows []models.ActivityLog) {
	seen := map[int64]bool{}
	var ids []any
	for _, row := range rows {
		if row.CauserType != nil && *row.CauserType == "User" && row.CauserID != nil {
			if id, err := strconv.ParseInt(*row.CauserID, 10, 64); err == nil && id > 0 && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return
	}

	users, err := model.Query[models.User]().WhereIn("id", ids).Get(r)
	if err != nil {
		return
	}
	byID := make(map[string]models.User, len(users))
	for _, u := range users {
		byID[strconv.FormatInt(u.ID, 10)] = u
	}
	for i := range rows {
		if rows[i].CauserType != nil && *rows[i].CauserType == "User" && rows[i].CauserID != nil {
			if u, ok := byID[*rows[i].CauserID]; ok {
				rows[i].CauserName = u.Name
				rows[i].CauserEmail = u.Email
			}
		}
	}
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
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
	return raw
}
