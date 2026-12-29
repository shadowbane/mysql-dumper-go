package feature_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/seeders"
	"app/models"
	"app/services"
	"app/services/backupconfig"
	"app/services/mailer"
	"app/tests"
)

func TestLoginRecordsActivityLogAndUpdatesUserTimestamps(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "master.key")
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SECRETS_KEY_PATH": keyPath,
		"TRUSTED_PROXIES":  "127.0.0.1,::1",
	}))
	ctx := client.Context()
	svc := services.From(ctx)

	memberRole := seedRole(t, ctx, "Member", "member")
	user := seedUserWithRole(t, ctx, "audit-login@example.com", "unused", memberRole)

	var sent []mailer.Message
	svc.SendMailFunc = func(_ context.Context, _ backupconfig.MailConfig, msg mailer.Message) error {
		sent = append(sent, msg)
		return nil
	}

	client.From("/login").PostJSON("/login/request-token", map[string]any{
		"email": user.Email,
	}).AssertRedirect("/login")

	matches := tokenBodyRegex.FindStringSubmatch(sent[0].TextBody)
	if len(matches) != 2 {
		t.Fatalf("failed to extract login code from %q", sent[0].TextBody)
	}

	client.WithIP("127.0.0.1").
		WithHeader("Cf-Connecting-IP", "203.0.113.42").
		WithHeader("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36").
		From("/login").
		PostJSON("/login/verify-token", map[string]any{
			"email": user.Email,
			"token": matches[1],
		}).AssertRedirect("/dashboard").AssertAuthenticatedAs(&user)

	reloaded, err := model.Find[models.User](ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.LastLoginAt == nil || reloaded.LastActiveAt == nil {
		t.Fatalf("expected last_login_at and last_active_at to be populated, got login=%v active=%v", reloaded.LastLoginAt, reloaded.LastActiveAt)
	}

	logs, err := model.Query[models.ActivityLog]().
		WhereEq("causer_id", strconv.FormatInt(user.ID, 10)).
		WhereEq("event", "login").
		Get(ctx)
	if err != nil || len(logs) != 1 {
		t.Fatalf("expected 1 login activity log, got %d (err=%v)", len(logs), err)
	}
	if logs[0].IP == nil || *logs[0].IP != "203.0.113.42" {
		t.Fatalf("expected IP 203.0.113.42, got %v", logs[0].IP)
	}
	if logs[0].BrowserDetail == nil || logs[0].BrowserDetail.V.BrowserFamily != "Chrome" || logs[0].BrowserDetail.V.OSFamily != "macOS" {
		t.Fatalf("unexpected browser_detail: %+v", logs[0].BrowserDetail)
	}

	// Logout also records an activity log.
	client.Post("/logout", nil).AssertRedirect("/login")
	logoutLogs, err := model.Query[models.ActivityLog]().
		WhereEq("causer_id", strconv.FormatInt(user.ID, 10)).
		WhereEq("event", "logout").
		Get(ctx)
	if err != nil || len(logoutLogs) != 1 {
		t.Fatalf("expected 1 logout activity log, got %d (err=%v)", len(logoutLogs), err)
	}
}

func TestAuditLogsRedactsSecretsHandlesImpersonationAndFilters(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "master.key")
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SECRETS_KEY_PATH": keyPath,
	}))
	ctx := client.Context()

	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	memberRole := seedRole(t, ctx, "Member", "member")
	admin := seedUserWithRole(t, ctx, "audit-admin@example.com", "pw", adminRole)
	member := seedUserWithRole(t, ctx, "audit-member@example.com", "pw", memberRole)

	if err := seeders.SeedSettings(ctx); err != nil {
		t.Fatal(err)
	}

	// Member is forbidden from /audit-logs.
	client.ActingAs(&member).Get("/audit-logs").AssertForbidden()

	// Admin updates a secret setting -> value must be redacted in activity_log!
	authedAdmin := client.ActingAs(&admin)
	mailPwRow, err := model.Query[models.Setting]().WhereEq("key", "mail.password").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	authedAdmin.PutJSON(fmt.Sprintf("/settings/%d", mailPwRow.ID), map[string]any{
		"value": "super-secret-smtp-password",
	}).AssertRedirect("/settings")

	settingLogs, err := model.Query[models.ActivityLog]().WhereEq("log_name", "setting").Get(ctx)
	if err != nil || len(settingLogs) != 1 {
		t.Fatalf("expected 1 setting activity log, got %d (err=%v)", len(settingLogs), err)
	}
	if settingLogs[0].Properties == nil || settingLogs[0].Properties.V["value"] != "[REDACTED]" {
		t.Fatalf("expected secret setting value to be [REDACTED], got %+v", settingLogs[0].Properties)
	}

	// Impersonation: admin impersonates member, member updates profile ->
	// impersonator_admin_id is recorded, and member.last_login_at / last_active_at stay nil!
	authedAdmin.Post("/user/"+strconv.FormatInt(member.ID, 10)+"/impersonate", nil).
		AssertRedirect("/dashboard")

	// Session now holds impersonator_id and logged-in user = member.
	client.From("/account-settings/profile").PatchJSON("/account-settings/profile", map[string]any{
		"name": "Impersonated Rename",
	}).AssertRedirectBack()

	reloadedMember, err := model.Find[models.User](ctx, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloadedMember.LastLoginAt != nil || reloadedMember.LastActiveAt != nil {
		t.Fatalf("expected impersonated user timestamps to remain nil, got login=%v active=%v",
			reloadedMember.LastLoginAt, reloadedMember.LastActiveAt)
	}

	profLogs, err := model.Query[models.ActivityLog]().WhereEq("event", "profile_updated").Get(ctx)
	if err != nil || len(profLogs) != 1 {
		t.Fatalf("expected 1 profile_updated log, got %d (err=%v)", len(profLogs), err)
	}
	if profLogs[0].Properties == nil || profLogs[0].Properties.V["impersonator_admin_id"] == nil {
		t.Fatalf("expected impersonator_admin_id in properties, got %+v", profLogs[0].Properties)
	}

	// Stop impersonating and test /audit-logs + /user sorting.
	client.Post("/stop-impersonating", nil).AssertRedirect("/user")

	authedAdmin = client.ActingAs(&admin)
	authedAdmin.Get("/audit-logs").
		AssertOK().
		AssertInertia("admin/audit-logs/index")

	authedAdmin.Get("/audit-logs?user="+strconv.FormatInt(admin.ID, 10)+"&log_name=setting").
		AssertOK().
		AssertInertia("admin/audit-logs/index").
		AssertProp("selectedUser.id", admin.ID)

	// Multi-user filter (?user=1,2) returns logs for both users with selectedUser=nil,
	// and duplicate user IDs (?user=1,1) are handled cleanly.
	authedAdmin.Get("/audit-logs?user="+strconv.FormatInt(admin.ID, 10)+","+strconv.FormatInt(member.ID, 10)).
		AssertOK().
		AssertInertia("admin/audit-logs/index").
		AssertProp("selectedUser", nil)

	authedAdmin.Get("/audit-logs?user="+strconv.FormatInt(member.ID, 10)).
		AssertOK().
		AssertInertia("admin/audit-logs/index").
		AssertProp("selectedUser.id", member.ID)

	authedAdmin.Get("/audit-logs?user="+strconv.FormatInt(admin.ID, 10)+","+strconv.FormatInt(admin.ID, 10)).
		AssertOK().
		AssertInertia("admin/audit-logs/index")

	// User index supports sorting by last_login_at and last_active_at.
	now := time.Now().UTC()
	_, _ = model.Query[models.User]().WhereEq("id", admin.ID).Count(ctx)
	authedAdmin.Get("/user?sort_by=last_login_at&sort_direction=desc").
		AssertOK().
		AssertInertia("admin/users/index")
	authedAdmin.Get("/user?sort_by=last_active_at&sort_direction=desc").
		AssertOK().
		AssertInertia("admin/users/index")
	_ = now
}
