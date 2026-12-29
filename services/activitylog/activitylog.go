package activitylog

import (
	"log/slog"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

const sessionImpersonatorID = "impersonator_id"

type Entry struct {
	LogName     string
	Event       string
	Description string
	SubjectType string
	SubjectID   string
	Causer      *models.User
	Properties  map[string]any
	BatchUUID   string
}

// Record writes a Spatie-style activity_log entry with IP, parsed browser_detail,
// impersonator attribution, and sanitized properties, and touches users.last_active_at
// for the real acting user (ignoring impersonated target accounts).
// Errors are logged and never fail the calling request.
func Record(r *web.Request, e Entry) {
	if r == nil {
		return
	}

	causer := e.Causer
	if causer == nil {
		if u, ok := models.CurrentUser(r); ok {
			causer = u
		}
	}

	var causerType, causerID *string
	if causer != nil && causer.ID > 0 {
		t := "User"
		idStr := strconv.FormatInt(causer.ID, 10)
		causerType = &t
		causerID = &idStr
	}

	impersonatorID := resolveImpersonatorID(r)

	props := sanitizeProperties(e.Properties)
	if impersonatorID > 0 {
		if props == nil {
			props = map[string]any{}
		}
		props["impersonator_admin_id"] = impersonatorID
	}

	ip := resolveClientIP(r)
	browser := ParseUserAgent(r.UserAgent())
	now := date.Now(r).UTC()

	var logName, event, subjectType, subjectID, ipPtr, batchUUID *string
	if v := strings.TrimSpace(e.LogName); v != "" {
		logName = &v
	}
	if v := strings.TrimSpace(e.Event); v != "" {
		event = &v
	}
	if v := strings.TrimSpace(e.SubjectType); v != "" {
		subjectType = &v
	}
	if v := strings.TrimSpace(e.SubjectID); v != "" {
		subjectID = &v
	}
	if ip != "" {
		ipPtr = &ip
	}
	if v := strings.TrimSpace(e.BatchUUID); v != "" {
		batchUUID = &v
	}

	browserJSON := db.NewJSON(browser)
	var propsJSON *db.JSON[map[string]any]
	if len(props) > 0 {
		pj := db.NewJSON(props)
		propsJSON = &pj
	}

	row := models.ActivityLog{
		LogName:       logName,
		Description:   e.Description,
		Event:         event,
		SubjectType:   subjectType,
		SubjectID:     subjectID,
		CauserType:    causerType,
		CauserID:      causerID,
		IP:            ipPtr,
		BrowserDetail: &browserJSON,
		Properties:    propsJSON,
		BatchUUID:     batchUUID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := model.Create(r, &row); err != nil {
		slog.WarnContext(r, "failed to record activity log", "event", e.Event, "error", err)
		return
	}

	// Touch last_active_at on the real acting user (admin if impersonating, else causer).
	if impersonatorID > 0 {
		touchUserTimestamp(r, impersonatorID, map[string]any{"last_active_at": now})
	} else if causer != nil && causer.ID > 0 {
		touchUserTimestamp(r, causer.ID, map[string]any{"last_active_at": now})
	}
}

// RecordLogin updates users.last_login_at and users.last_active_at and writes an
// auth/login activity_log entry.
func RecordLogin(r *web.Request, user *models.User, method string) {
	if r == nil || user == nil || user.ID <= 0 {
		return
	}

	now := date.Now(r).UTC()
	touchUserTimestamp(r, user.ID, map[string]any{
		"last_login_at":  now,
		"last_active_at": now,
	})

	Record(r, Entry{
		LogName:     "auth",
		Event:       "login",
		Description: "Signed in via " + method,
		SubjectType: "User",
		SubjectID:   strconv.FormatInt(user.ID, 10),
		Causer:      user,
		Properties:  map[string]any{"method": method},
	})
}

func touchUserTimestamp(r *web.Request, userID int64, values map[string]any) {
	if userID <= 0 {
		return
	}
	if _, err := db.Table("users").WhereEq("id", userID).Update(r, db.Values(values)); err != nil {
		slog.WarnContext(r, "failed to update user activity timestamp", "user_id", userID, "error", err)
	}
}

func resolveImpersonatorID(r *web.Request) int64 {
	if !r.HasSession() {
		return 0
	}
	raw, ok := r.Session().Get(sessionImpersonatorID).(string)
	if !ok || raw == "" {
		return 0
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

func resolveClientIP(r *web.Request) string {
	if cfIP := strings.TrimSpace(r.Header.Get("Cf-Connecting-IP")); cfIP != "" {
		return cfIP
	}
	return strings.TrimSpace(r.IP())
}

func sanitizeProperties(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if isSensitiveKey(k) {
			out[k] = "[REDACTED]"
			continue
		}
		out[k] = sanitizeValue(v)
	}
	return out
}

func sanitizeValue(v any) any {
	switch typed := v.(type) {
	case map[string]any:
		return sanitizeProperties(typed)
	case []any:
		cp := make([]any, len(typed))
		for i, item := range typed {
			cp[i] = sanitizeValue(item)
		}
		return cp
	case time.Time:
		return typed.UTC().Format(time.RFC3339)
	default:
		return v
	}
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, needle := range []string{"password", "secret", "token", "private_key", "passphrase", "credential", "encrypted"} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}
