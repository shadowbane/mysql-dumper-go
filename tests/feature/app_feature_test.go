package feature_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/url"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/services/backupconfig"
	"app/services/mailer"
	"app/services/menu"
	"app/tests"
)

func seedRole(t *testing.T, ctx context.Context, name, slug string) models.Role {
	t.Helper()
	now := time.Now().UTC()
	r := models.Role{Name: name, Slug: slug, CreatedAt: now, UpdatedAt: now}
	if err := model.Create(ctx, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func seedUserWithRole(t *testing.T, ctx context.Context, email, password string, role models.Role) models.User {
	t.Helper()
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	u := models.User{
		Name:      email,
		Email:     email,
		Password:  hashed,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := model.Create(ctx, &u); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("role_user").Insert(ctx, db.Values{
		"user_id": u.ID, "role_id": role.ID, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestPHPLaravelCryptAndBcryptCompatibility(t *testing.T) {
	// Laravel Classic AES-256-CBC payload produced with key = 32 bytes of 0x07.
	keyBytes := bytes.Repeat([]byte{7}, 32)
	appKey := "base64:" + base64.StdEncoding.EncodeToString(keyBytes)
	laravelAES256CBC := "eyJpdiI6Inl5QmRvUE4wQnN0VW9vOUR1TUloRGc9PSIsInZhbHVlIjoiQzZxQktOa1hrVE5TWEl4YUVCdWlPM2d1cW0xbCszeWpTbHJEMjFNVldXK1lxZXhCSXJMaFNIOTYvdVI3bWY5cERlclBna0p0NXpMS2Z5UjN4d25wTGc9PSIsIm1hYyI6ImU2NGI2ODEzMGU5YWU1MjFhZGEwNDdlZmEyOGQwYmEwOWYyMzgyNzllYmY4NjMyYjNiN2Q1ODFiNGNhYmRjYTgiLCJ0YWciOiIifQ=="

	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_KEY": appKey,
	}))
	ctx := client.Context()

	plain, err := crypt.DecryptString(ctx, laravelAES256CBC)
	if err != nil {
		t.Fatalf("failed to decrypt Laravel PHP payload: %v", err)
	}
	if plain != "Hello from Laravel, with ünïcödé & </script>" {
		t.Fatalf("unexpected decrypted value: %q", plain)
	}

	// Verify PHP $2y$ bcrypt hash via hash.Check.
	rawHash, err := bcrypt.GenerateFromPassword([]byte("s3cr3t-pass"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	phpHash := "$2y$" + string(rawHash[4:])
	if !hash.Check("s3cr3t-pass", phpHash) {
		t.Fatalf("expected hash.Check to accept PHP $2y$ bcrypt hash")
	}
}

func TestImpersonationAndRemovedTwoFactorRoutes(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	memberRole := seedRole(t, ctx, "Member", "member")

	admin := seedUserWithRole(t, ctx, "admin@example.com", "password123", adminRole)
	member := seedUserWithRole(t, ctx, "member@example.com", "password123", memberRole)

	adminClient := client.ActingAs(&admin)
	adminClient.Get("/account-settings/two-factor").AssertNotFound()
	client.Get("/two-factor-challenge").AssertNotFound()

	// Impersonate member, then stop impersonating back to admin.
	adminClient.Post("/user/"+strconv.FormatInt(member.ID, 10)+"/impersonate", nil).AssertRedirect("/dashboard")
	adminClient.Get("/dashboard").AssertOK()
	adminClient.Post("/stop-impersonating", nil).AssertRedirect("/user")
	adminClient.Get("/user").AssertOK()
}

func TestEmailCannotBeChangedOnProfileOrUserEdit(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	memberRole := seedRole(t, ctx, "Member", "member")

	admin := seedUserWithRole(t, ctx, "admin-email@example.com", "password123", adminRole)
	member := seedUserWithRole(t, ctx, "member-email@example.com", "password123", memberRole)

	adminClient := client.ActingAs(&admin)
	adminClient.From("/account-settings/profile").PatchJSON("/account-settings/profile", map[string]any{
		"name":  "Updated Admin",
		"email": "new-email@example.com",
	}).AssertRedirectBack()

	reloadedAdmin, err := model.Find[models.User](ctx, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloadedAdmin.Name != "Updated Admin" {
		t.Fatalf("expected admin name updated, got %q", reloadedAdmin.Name)
	}
	if reloadedAdmin.Email != "admin-email@example.com" {
		t.Fatalf("expected admin email unchanged, got %q", reloadedAdmin.Email)
	}

	adminClient.PutJSON("/user/"+strconv.FormatInt(member.ID, 10), map[string]any{
		"name":         "Updated Member",
		"email":        "hacked@example.com",
		"roles":        []int64{memberRole.ID},
		"data_sources": []string{},
	}).AssertRedirect("/user")

	reloadedMember, err := model.Find[models.User](ctx, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloadedMember.Name != "Updated Member" {
		t.Fatalf("expected member name updated, got %q", reloadedMember.Name)
	}
	if reloadedMember.Email != "member-email@example.com" {
		t.Fatalf("expected member email unchanged, got %q", reloadedMember.Email)
	}
}

func TestMemberBackupLogLockPolicyAndMenuReorder(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"BACKUP_MEMBERS_CAN_LOCK":   "true",
		"BACKUP_MEMBERS_CAN_UNLOCK": "false",
	}))
	ctx := client.Context()
	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	memberRole := seedRole(t, ctx, "Member", "member")
	admin := seedUserWithRole(t, ctx, "admin2@example.com", "password123", adminRole)
	member := seedUserWithRole(t, ctx, "member2@example.com", "password123", memberRole)

	now := time.Now().UTC()
	ds := models.DataSource{
		Name: "Assigned DB", Host: "127.0.0.1", Port: 3306, Database: "assigned",
		Username: "root", Password: crypt.NewEncrypted("secret"), IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(ctx, &ds); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("data_source_user").Insert(ctx, db.Values{
		"data_source_id": ds.ID, "user_id": member.ID, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}
	logRec := models.BackupLog{
		DataSourceID: ds.ID, Status: models.StatusCompleted, Type: models.BackupTypeManual,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(ctx, &logRec); err != nil {
		t.Fatal(err)
	}

	// Member can lock when BACKUP_MEMBERS_CAN_LOCK=true, but cannot unlock when false.
	memberClient := client.ActingAs(&member)
	memberClient.From("/backup-logs/"+logRec.ID).PostJSON("/backup-logs/"+logRec.ID+"/lock", map[string]any{
		"log_id": logRec.ID, "locked": true,
	}).AssertRedirectBack()
	afterLock, _ := model.Find[models.BackupLog](ctx, logRec.ID)
	if !afterLock.Locked {
		t.Fatalf("expected member to be able to lock backup log")
	}

	memberClient.From("/backup-logs/"+logRec.ID).PostJSON("/backup-logs/"+logRec.ID+"/lock", map[string]any{
		"log_id": logRec.ID, "locked": false,
	}).AssertForbidden()

	// Menu items: create two, reorder nested, verify admin vs member visibility.
	link1, link2 := "/data-sources", "/user"
	m1 := models.MenuItem{Name: "Sources", Link: &link1, AdminRoute: false, CreatedAt: now, UpdatedAt: now}
	m2 := models.MenuItem{Name: "Users", Link: &link2, AdminRoute: true, CreatedAt: now, UpdatedAt: now}
	if err := model.Create(ctx, &m1); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &m2); err != nil {
		t.Fatal(err)
	}
	if err := menu.SaveReorder(ctx, []menu.ReorderNode{
		{ID: m1.ID, Children: []menu.ReorderNode{{ID: m2.ID}}},
	}); err != nil {
		t.Fatal(err)
	}

	adminTree, err := menu.Tree(ctx, &admin)
	if err != nil || len(adminTree) != 1 || len(adminTree[0].Children) != 1 {
		t.Fatalf("unexpected admin menu tree: %+v (err=%v)", adminTree, err)
	}
	memberTree, err := menu.Tree(ctx, &member)
	if err != nil || len(memberTree) != 1 || len(memberTree[0].Children) != 0 {
		t.Fatalf("expected admin_route child hidden from member, got: %+v (err=%v)", memberTree, err)
	}
}

func TestLoginValidationErrorsAndSuccess(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	memberRole := seedRole(t, ctx, "Member", "member")
	user := seedUserWithRole(t, ctx, "user@example.com", "password123", memberRole)

	// Invalid email format redirects back with validation error.
	client.From("/login").Post("/login", url.Values{
		"email": {"not-an-email"},
	}).AssertRedirectBack().
		AssertGuest().
		AssertInertia("auth/login")

	// Valid email request issues a passwordless login token without leaking passwords.
	var sentSubject, sentBody string
	svc := services.From(ctx)
	svc.SendMailFunc = func(_ context.Context, _ backupconfig.MailConfig, msg mailer.Message) error {
		sentSubject = msg.Subject
		sentBody = msg.TextBody
		return nil
	}

	res := client.From("/login").PostJSON("/login/request-token", map[string]any{
		"email": user.Email,
	}).AssertRedirect("/login").AssertGuest()

	if sentBody == "" || sentSubject == "" {
		t.Fatalf("expected passwordless email to be sent; response=%s", res.Body)
	}
}

func TestAdministrationPagesRenderWithExpectedProps(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	admin := seedUserWithRole(t, ctx, "admin-ui@example.com", "password123", adminRole)
	adminClient := client.ActingAs(&admin)

	adminClient.Get("/user").
		AssertOK().
		AssertInertia("admin/users/index").
		AssertProp("permissions.create", true).
		AssertProp("permissions.update", true).
		AssertProp("permissions.delete", true).
		AssertPropCount("allRoles", 1)

	adminClient.Get("/role").
		AssertOK().
		AssertInertia("admin/roles/index").
		AssertProp("permissions.read", true).
		AssertProp("permissions.create", false).
		AssertProp("permissions.update", false).
		AssertProp("permissions.delete", false).
		AssertPropCount("roles.data", 1)

	adminClient.Get("/role/create").AssertNotFound()
	adminClient.PostJSON("/role", map[string]any{"name": "Auditor"}).AssertStatus(405)
	adminClient.Get("/role/1/edit").AssertNotFound()
	adminClient.PutJSON("/role/1", map[string]any{"name": "Updated"}).AssertNotFound()
	adminClient.Delete("/role/1").AssertNotFound()

	adminClient.Get("/menu-item").
		AssertOK().
		AssertInertia("admin/menu-items/index").
		AssertProp("permissions.create", true)

	adminClient.Get("/menu-item/create").
		AssertOK().
		AssertInertia("admin/menu-items/create").
		AssertProp("permissions.create", true).
		AssertPropCount("parents", 0)

	adminClient.Get("/menu-item/reorder").
		AssertOK().
		AssertInertia("admin/menu-items/reorder").
		AssertProp("permissions.update", true)

	adminClient.Get("/backup-logs").
		AssertOK().
		AssertInertia("backup-logs/index")
}

func TestDeleteBackupFileRedirectsCleanlyBehindHTTPSProxy(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"TRUSTED_PROXIES":     "127.0.0.1,::1",
		"BACKUP_DESTINATIONS": `[{"class":"local","disk":"local","path":"database-backups"}]`,
	}))
	ctx := client.Context()
	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	admin := seedUserWithRole(t, ctx, "delete-admin@example.com", "password123", adminRole)

	now := time.Now().UTC()
	ds := models.DataSource{
		Name: "Del DB", Host: "127.0.0.1", Port: 3306, Database: "deldb",
		Username: "root", Password: crypt.NewEncrypted("pw"), IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(ctx, &ds); err != nil {
		t.Fatal(err)
	}
	logRec := models.BackupLog{
		DataSourceID: ds.ID, Status: models.StatusCompleted, Type: models.BackupTypeManual,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(ctx, &logRec); err != nil {
		t.Fatal(err)
	}
	morph := models.BackupLogMorphType
	fileableID := logRec.ID
	fileRec := models.File{
		Filename:     "del.zip",
		Path:         "database-backups/del.zip",
		Disk:         "local",
		SizeBytes:    12,
		FileableType: &morph,
		FileableID:   &fileableID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := model.Create(ctx, &fileRec); err != nil {
		t.Fatal(err)
	}

	adminClient := client.ActingAs(&admin).
		WithIP("127.0.0.1").
		WithHeader("X-Forwarded-Proto", "https")

	// Simulate an unrelated 404 (like /herd-studio/loader.js) before deleting the file.
	adminClient.Get("/herd-studio/loader.js").AssertNotFound()

	// DELETE must redirect to the backup log show page (never /herd-studio/loader.js) and soft-delete the file.
	adminClient.WithoutRedirects().
		Delete("/backup-logs/" + logRec.ID + "/files/" + fileRec.ID).
		AssertRedirect("/backup-logs/" + logRec.ID)

	reloaded, err := model.Find[models.File](ctx, fileRec.ID)
	if err != nil || reloaded.DeletedAt == nil {
		t.Fatalf("expected file to be soft-deleted, got %+v (err=%v)", reloaded, err)
	}
}

func TestDeleteDataSourceWithBackupLogsShowsWarning(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	admin := seedUserWithRole(t, ctx, "ds-admin@example.com", "password123", adminRole)

	now := time.Now().UTC()
	ds := models.DataSource{
		Name: "Protected DB", Host: "127.0.0.1", Port: 3306, Database: "protected",
		Username: "root", Password: crypt.NewEncrypted("pw"), IsActive: true,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(ctx, &ds); err != nil {
		t.Fatal(err)
	}
	logRec := models.BackupLog{
		DataSourceID: ds.ID, Status: models.StatusCompleted, Type: models.BackupTypeManual,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(ctx, &logRec); err != nil {
		t.Fatal(err)
	}

	adminClient := client.ActingAs(&admin)
	adminClient.Delete("/data-sources/"+ds.ID).
		AssertRedirect("/data-sources").
		AssertInertia("data-sources/index").
		AssertProp("flash.warning", "This data source cannot be deleted because it has existing backup logs. Deactivate it instead.").
		AssertProp("flash.error", nil)

	if _, err := model.Find[models.DataSource](ctx, ds.ID); err != nil {
		t.Fatalf("expected data source to remain intact, got err: %v", err)
	}
}
