package adminsettings

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/handlers/paginate"
	"app/models"
	"app/policies"
	"app/services"
	"app/services/activitylog"
	settingsvc "app/services/settings"
)

type UpdateForm struct {
	Value any `json:"value"`
}

func (f *UpdateForm) Rules() validation.Rules {
	return validation.For(f)
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSettings()); err != nil {
		return web.Fail(err)
	}

	page, perPage, offset := paginate.Params(r, 25)
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	group := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("group")))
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

	allRows, err := model.Query[models.Setting]().OrderBy("key").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	groupSet := map[string]struct{}{}
	for i := range allRows {
		if idx := strings.IndexByte(allRows[i].Key, '.'); idx > 0 {
			groupSet[allRows[i].Key[:idx]] = struct{}{}
		}
	}
	groups := make([]string, 0, len(groupSet))
	for g := range groupSet {
		groups = append(groups, g)
	}
	sort.Strings(groups)

	filtered := make([]models.Setting, 0, len(allRows))
	for i := range allRows {
		row := allRows[i]
		row.ParseField()
		maskSecret(&row)

		if group != "" && !strings.HasPrefix(strings.ToLower(row.Key), group+".") {
			continue
		}
		if search != "" {
			desc := ""
			if row.Description != nil {
				desc = *row.Description
			}
			if !strings.Contains(strings.ToLower(row.Name), search) &&
				!strings.Contains(strings.ToLower(row.Key), search) &&
				!strings.Contains(strings.ToLower(desc), search) {
				continue
			}
		}
		filtered = append(filtered, row)
	}

	sort.Slice(filtered, func(i, j int) bool {
		var less bool
		switch sortBy {
		case "name":
			less = strings.ToLower(filtered[i].Name) < strings.ToLower(filtered[j].Name)
		case "updated_at":
			less = filtered[i].UpdatedAt.Before(filtered[j].UpdatedAt)
		default:
			less = strings.ToLower(filtered[i].Key) < strings.ToLower(filtered[j].Key)
		}
		if dir == "desc" {
			return !less
		}
		return less
	})

	total := int64(len(filtered))
	var paged []models.Setting
	if offset < len(filtered) {
		end := offset + perPage
		if end > len(filtered) {
			end = len(filtered)
		}
		paged = filtered[offset:end]
	} else {
		paged = []models.Setting{}
	}

	return inertia.Render("admin/settings/index", inertia.Props{
		"settings": paginate.Build(r, paged, total, page, perPage),
		"groups":   groups,
		"filters": map[string]string{
			"search":    search,
			"group":     group,
			"sort":      sortBy,
			"direction": dir,
		},
		"permissions": map[string]bool{
			"create": false,
			"read":   true,
			"update": true,
			"delete": false,
		},
	})
}

func Edit(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSettings()); err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("setting"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	setting, err := model.Find[models.Setting](r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	setting.ParseField()
	maskSecret(&setting)

	return inertia.Render("admin/settings/edit", inertia.Props{
		"setting": setting,
	})
}

func Update(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ManageSettings()); err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("setting"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	setting, err := model.Find[models.Setting](r, id)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[UpdateForm]()
	if err != nil {
		return web.Back().WithError("value", "Invalid setting payload.")
	}

	def := setting.ParseField()
	rawStr := stringifyValue(form.Value)

	switch def.Type {
	case "checkbox":
		if isTruthy(form.Value) {
			v := "1"
			setting.Value = &v
		} else {
			v := "0"
			setting.Value = &v
		}

	case "secret":
		trimmed := strings.TrimSpace(rawStr)
		if trimmed != "" {
			enc, err := services.From(r).Vault.EncryptString(trimmed)
			if err != nil {
				return web.Back().WithError("value", "Failed to encrypt secret value.")
			}
			setting.Value = &enc
		}
		// Blank input preserves the existing encrypted secret.

	case "select2_from_array":
		trimmed := strings.TrimSpace(rawStr)
		if len(def.Options) > 0 {
			if _, ok := def.Options[trimmed]; !ok {
				return web.Back().WithError("value", "Please choose a valid option.")
			}
		}
		setting.Value = &trimmed

	default:
		trimmed := strings.TrimSpace(rawStr)
		if errMsg := validateKnownSetting(setting.Key, trimmed); errMsg != "" {
			return web.Back().WithError("value", errMsg)
		}
		setting.Value = &trimmed
	}

	setting.UpdatedAt = time.Now().UTC()
	if err := model.Save(r, &setting); err != nil {
		return web.Fail(err)
	}

	settingsvc.Invalidate(r)
	var loggedVal any
	if def.Type == "secret" {
		loggedVal = "[REDACTED]"
	} else if setting.Value != nil {
		loggedVal = *setting.Value
	}
	activitylog.Record(r, activitylog.Entry{
		LogName:     "setting",
		Event:       "updated",
		Description: "Updated setting " + setting.Key,
		SubjectType: "Setting",
		SubjectID:   strconv.FormatInt(setting.ID, 10),
		Properties:  map[string]any{"key": setting.Key, "value": loggedVal},
	})
	return web.Redirect("/settings").With("success", "Setting updated successfully.")
}

func maskSecret(s *models.Setting) {
	if s.FieldDefinition.Type != "secret" {
		return
	}
	s.HasSecret = s.Value != nil && strings.TrimSpace(*s.Value) != ""
	s.Value = nil
}

func stringifyValue(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case bool:
		if val {
			return "1"
		}
		return "0"
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	default:
		return fmt.Sprint(val)
	}
}

func isTruthy(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case float64:
		return val != 0
	case string:
		s := strings.ToLower(strings.TrimSpace(val))
		return s == "1" || s == "true" || s == "yes" || s == "on"
	default:
		return false
	}
}

func validateKnownSetting(key, val string) string {
	if val == "" {
		return ""
	}
	checkIntRange := func(min, max int, label string) string {
		n, err := strconv.Atoi(val)
		if err != nil || n < min || n > max {
			return fmt.Sprintf("%s must be a whole number between %d and %d.", label, min, max)
		}
		return ""
	}
	switch key {
	case "backup.compression.level":
		return checkIntRange(0, 9, "Compression level")
	case "backup.delivery.max_attempts":
		return checkIntRange(1, 20, "Max delivery attempts")
	case "backup.delivery.retry_base_seconds":
		return checkIntRange(1, 86400, "Retry base seconds")
	case "backup.delivery.retry_max_seconds":
		return checkIntRange(1, 86400, "Retry max seconds")
	case "backup.delivery.stuck_after_minutes":
		return checkIntRange(1, 10080, "Stuck threshold (minutes)")
	case "backup.cleanup.keep_all_days",
		"backup.cleanup.keep_daily_days",
		"backup.cleanup.keep_weekly_weeks",
		"backup.cleanup.keep_monthly_months",
		"backup.cleanup.keep_yearly_years":
		return checkIntRange(0, 1000000, "Retention value")
	case "mail.port":
		return checkIntRange(1, 65535, "SMTP port")
	case "auth.login.token_ttl_minutes":
		return checkIntRange(1, 60, "Login token expiry (minutes)")
	case "auth.login.resend_cooldown_seconds":
		return checkIntRange(5, 600, "Resend cooldown (seconds)")
	default:
		return ""
	}
}
