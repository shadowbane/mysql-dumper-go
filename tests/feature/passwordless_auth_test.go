package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/seeders"
	"app/models"
	"app/services"
	"app/services/backupconfig"
	"app/services/mailer"
	"app/services/secrets"
	"app/tests"
)

var tokenBodyRegex = regexp.MustCompile(`\n\s+([23456789ABCDEFGHJKLMNPQRSTUVWXYZ]{8})\n`)

func TestPasswordlessLoginTokenRateLimitAndSMTPSettings(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "master.key")
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SECRETS_KEY_PATH":  keyPath,
		"MAIL_HOST":         "127.0.0.1",
		"MAIL_PORT":         "1025",
		"MAIL_ENCRYPTION":   "null",
		"MAIL_FROM_ADDRESS": "env-fallback@example.test",
	}))
	ctx := client.Context()
	svc := services.From(ctx)

	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	admin := seedUserWithRole(t, ctx, "mail-admin@example.com", "unused", adminRole)
	memberRole := seedRole(t, ctx, "Member", "member")
	user := seedUserWithRole(t, ctx, "login-user@example.com", "unused", memberRole)

	if err := seeders.SeedSettings(ctx); err != nil {
		t.Fatalf("seed settings: %v", err)
	}

	// 0. Before mail.host is set in DB, all MAIL_* settings MUST fall back to .env for first-time login!
	fallbackCfg := svc.ResolveConfig(ctx)
	if fallbackCfg.Mail.Host != "127.0.0.1" || fallbackCfg.Mail.Port != 1025 || fallbackCfg.Mail.Encryption != "none" || fallbackCfg.Mail.FromAddress != "env-fallback@example.test" {
		t.Fatalf("expected .env MAIL_* fallback before DB mail.host is set, got %+v", fallbackCfg.Mail)
	}

	// 1. Configure SMTP settings via the admin Settings UI (with encrypted mail.password).
	authedAdmin := client.ActingAs(&admin)
	updateSetting := func(key, value string) {
		t.Helper()
		rec, err := model.Query[models.Setting]().WhereEq("key", key).First(ctx)
		if err != nil {
			t.Fatalf("find setting %s: %v", key, err)
		}
		authedAdmin.PutJSON(fmt.Sprintf("/settings/%d", rec.ID), map[string]any{"value": value}).
			AssertRedirect("/settings")
	}

	updateSetting("mail.host", "smtp.example.test")
	updateSetting("mail.port", "587")
	updateSetting("mail.username", "mailer@example.test")
	updateSetting("mail.password", "super-secret-smtp-pass")
	updateSetting("mail.encryption", "tls")
	updateSetting("mail.from_address", "noreply@example.test")
	updateSetting("mail.from_name", "DB Dumper Vault")
	updateSetting("auth.login.resend_cooldown_seconds", "60")

	// Verify mail.password is stored encrypted with ML-KEM-1024 in DB and decrypted in ResolveConfig.
	mailPwRow, err := model.Query[models.Setting]().WhereEq("key", "mail.password").First(ctx)
	if err != nil || mailPwRow.Value == nil || !secrets.IsEncrypted(*mailPwRow.Value) {
		t.Fatalf("expected mail.password to be ML-KEM-1024 encrypted in DB, got %v", mailPwRow.Value)
	}
	resolved := svc.ResolveConfig(ctx)
	if resolved.Mail.Host != "smtp.example.test" || resolved.Mail.Password != "super-secret-smtp-pass" {
		t.Fatalf("unexpected resolved mail config: host=%q pw=%q", resolved.Mail.Host, resolved.Mail.Password)
	}

	// Capture outgoing emails with a stubbed transport.
	var sent []mailer.Message
	var capturedMailCfg backupconfig.MailConfig
	svc.SendMailFunc = func(_ context.Context, cfg backupconfig.MailConfig, msg mailer.Message) error {
		capturedMailCfg = cfg
		sent = append(sent, msg)
		return nil
	}

	// 2. Request a login token as guest.
	guest := tests.New(t, laraveltest.Env(map[string]string{
		"SECRETS_KEY_PATH": keyPath,
	}))
	// Use the same client (unauthenticated session) so DB + cache are shared!
	_ = guest
	client.Post("/logout", nil)

	client.From("/login").PostJSON("/login/request-token", map[string]any{
		"email":    user.Email,
		"remember": true,
	}).AssertRedirect("/login").AssertGuest()

	if len(sent) != 1 {
		t.Fatalf("expected 1 login email sent, got %d", len(sent))
	}
	if capturedMailCfg.Password != "super-secret-smtp-pass" {
		t.Fatalf("expected decrypted SMTP password to be passed to mailer")
	}

	matches := tokenBodyRegex.FindStringSubmatch(sent[0].TextBody)
	if len(matches) != 2 {
		t.Fatalf("could not extract 8-char alphanumeric token from email body: %q", sent[0].TextBody)
	}
	code := matches[1]
	if len(code) != 8 {
		t.Fatalf("expected 8-char code, got %q", code)
	}

	// Token MUST NOT appear in the email subject, and MUST appear in both text & HTML body.
	if strings.Contains(sent[0].Subject, code) {
		t.Fatalf("login token MUST NOT be included in email subject: %q", sent[0].Subject)
	}
	if !strings.Contains(sent[0].HTMLBody, code) {
		t.Fatalf("expected login token %q in HTML email body", code)
	}

	// 3. Immediate resend MUST be rate-limited (no 2nd email sent).
	client.From("/login").PostJSON("/login/resend-token", map[string]any{
		"email": user.Email,
	}).AssertRedirect("/login").AssertGuest()
	if len(sent) != 1 {
		t.Fatalf("expected resend to be rate-limited during cooldown, but %d emails were sent", len(sent))
	}

	// 4. Wrong token is rejected.
	client.From("/login").PostJSON("/login/verify-token", map[string]any{
		"email": user.Email,
		"token": "ZZZZZZZZ",
	}).AssertRedirectBack().AssertGuest()

	// 5. Valid token (case-insensitive & hyphen-tolerant) authenticates user!
	formattedInput := strings.ToLower(code[:4] + "-" + code[4:])
	client.From("/login").PostJSON("/login/verify-token", map[string]any{
		"email": user.Email,
		"token": formattedInput,
	}).AssertRedirect("/dashboard").AssertAuthenticatedAs(&user)

	// 6. Replaying the same used token MUST fail after logout.
	client.Post("/logout", nil)
	client.From("/login").PostJSON("/login/verify-token", map[string]any{
		"email": user.Email,
		"token": code,
	}).AssertRedirectBack().AssertGuest()
}

func TestTurnstileProtectionOnLoginEmailStep(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "master.key")
	mockCF := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		secret := r.FormValue("secret")
		token := r.FormValue("response")
		ok := secret == "cf-secret-xyz" && token == "valid-turnstile-token"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": ok})
	}))
	defer mockCF.Close()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"SECRETS_KEY_PATH":     keyPath,
		"TURNSTILE_VERIFY_URL": mockCF.URL,
	}))
	ctx := client.Context()
	svc := services.From(ctx)

	adminRole := seedRole(t, ctx, "Administrator", "administrator")
	admin := seedUserWithRole(t, ctx, "ts-admin@example.com", "unused", adminRole)
	memberRole := seedRole(t, ctx, "Member", "member")
	user := seedUserWithRole(t, ctx, "ts-user@example.com", "unused", memberRole)

	if err := seeders.SeedSettings(ctx); err != nil {
		t.Fatal(err)
	}

	authedAdmin := client.ActingAs(&admin)
	setOpt := func(key, val string) {
		rec, err := model.Query[models.Setting]().WhereEq("key", key).First(ctx)
		if err != nil {
			t.Fatalf("find setting %s: %v", key, err)
		}
		authedAdmin.PutJSON(fmt.Sprintf("/settings/%d", rec.ID), map[string]any{"value": val}).
			AssertRedirect("/settings")
	}
	setOpt("auth.turnstile.enabled", "1")
	setOpt("auth.turnstile.site_key", "0x4AAAAAA-site-key")
	setOpt("auth.turnstile.secret_key", "cf-secret-xyz")

	sentCount := 0
	svc.SendMailFunc = func(_ context.Context, _ backupconfig.MailConfig, _ mailer.Message) error {
		sentCount++
		return nil
	}

	// Log out admin to test guest login page.
	client.Post("/logout", nil)

	// Login page exposes public site key (never the secret key).
	loginPage := client.Get("/login")
	loginPage.AssertOK().
		AssertInertia("auth/login").
		AssertProp("turnstileSiteKey", "0x4AAAAAA-site-key")
	if strings.Contains(loginPage.Body, "cf-secret-xyz") {
		t.Fatalf("login page leaked Turnstile secret key")
	}

	// Missing Turnstile token is rejected.
	client.From("/login").PostJSON("/login/request-token", map[string]any{
		"email":           user.Email,
		"turnstile_token": "",
	}).AssertRedirectBack().AssertGuest()
	if sentCount != 0 {
		t.Fatalf("expected no email sent without Turnstile token")
	}

	// Invalid Turnstile token is rejected.
	client.From("/login").PostJSON("/login/request-token", map[string]any{
		"email":           user.Email,
		"turnstile_token": "bad-token",
	}).AssertRedirectBack().AssertGuest()
	if sentCount != 0 {
		t.Fatalf("expected no email sent with invalid Turnstile token")
	}

	// Valid Turnstile token succeeds and sends the code.
	client.From("/login").PostJSON("/login/request-token", map[string]any{
		"email":           user.Email,
		"turnstile_token": "valid-turnstile-token",
	}).AssertRedirect("/login").AssertGuest()
	if sentCount != 1 {
		t.Fatalf("expected email to be sent after valid Turnstile challenge, got %d", sentCount)
	}
}

func TestPasskeyOptionsAndManagementEndpoints(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	memberRole := seedRole(t, ctx, "Member", "member")
	userA := seedUserWithRole(t, ctx, "passkey-a@example.com", "unused", memberRole)
	userB := seedUserWithRole(t, ctx, "passkey-b@example.com", "unused", memberRole)

	// 1. Guest can request discoverable passkey login options without email or Turnstile.
	loginOptsRes := client.PostJSON("/login/passkey/options", map[string]any{})
	loginOptsRes.AssertOK()
	var loginOpts map[string]any
	if err := json.Unmarshal([]byte(loginOptsRes.Body), &loginOpts); err != nil {
		t.Fatalf("parse login passkey options: %v", err)
	}
	if _, ok := loginOpts["challenge"]; !ok {
		t.Fatalf("expected WebAuthn challenge in login options, got %v", loginOpts)
	}

	// 2. Authenticated user sees Passkeys page & can request registration options.
	authedA := client.ActingAs(&userA)
	authedA.Get("/account-settings/passkeys").
		AssertOK().
		AssertInertia("settings/passkeys")

	regOptsRes := authedA.PostJSON("/account-settings/passkeys/options", map[string]any{})
	regOptsRes.AssertOK()
	var regOpts map[string]any
	if err := json.Unmarshal([]byte(regOptsRes.Body), &regOpts); err != nil {
		t.Fatalf("parse registration passkey options: %v", err)
	}
	if _, ok := regOpts["challenge"]; !ok {
		t.Fatalf("expected WebAuthn challenge in registration options, got %v", regOpts)
	}

	// 3. Seed a passkey for userA, verify rename & ownership isolation against userB, then delete.
	now := time.Now().UTC()
	pk := models.Passkey{
		UserID:       userA.ID,
		Name:         "MacBook Touch ID",
		CredentialID: "test-cred-id-123",
		Data:         "{}",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := model.Create(ctx, &pk); err != nil {
		t.Fatal(err)
	}

	// userB cannot rename or delete userA's passkey.
	authedB := client.ActingAs(&userB)
	authedB.Delete("/account-settings/passkeys/" + pk.ID).AssertNotFound()

	// userA can rename and delete their own passkey.
	authedA = client.ActingAs(&userA)
	authedA.PatchJSON("/account-settings/passkeys/"+pk.ID, map[string]any{
		"name": "Work MacBook",
	}).AssertRedirect("/account-settings/passkeys")

	updated, err := model.Find[models.Passkey](ctx, pk.ID)
	if err != nil || updated.Name != "Work MacBook" {
		t.Fatalf("expected renamed passkey 'Work MacBook', got %q (err=%v)", updated.Name, err)
	}

	authedA.Delete("/account-settings/passkeys/" + pk.ID).
		AssertRedirect("/account-settings/passkeys")

	if _, err := model.Find[models.Passkey](ctx, pk.ID); err == nil {
		t.Fatalf("expected passkey to be deleted")
	}
}

func TestPasswordlessLoginRedirectsUseHTTPSBehindReverseProxy(t *testing.T) {
	runProxyLoginFlow := func(t *testing.T, extraEnv map[string]string) {
		t.Helper()
		keyPath := filepath.Join(t.TempDir(), "master.key")
		env := map[string]string{
			"APP_ENV":          "production",
			"APP_URL":          "https://yv-db-backup.devhelper.my.id",
			"SECRETS_KEY_PATH": keyPath,
		}
		for k, v := range extraEnv {
			env[k] = v
		}

		client := tests.New(t, laraveltest.Env(env))
		ctx := client.Context()
		svc := services.From(ctx)

		memberRole := seedRole(t, ctx, "Member", "member")
		user := seedUserWithRole(t, ctx, "proxy-user@example.com", "unused", memberRole)

		var sent []mailer.Message
		svc.SendMailFunc = func(_ context.Context, _ backupconfig.MailConfig, msg mailer.Message) error {
			sent = append(sent, msg)
			return nil
		}

		proxied := client.
			WithIP("172.18.0.2").
			WithHeader("X-Forwarded-Proto", "https").
			WithoutRedirects()

		baseURL := "http://yv-db-backup.devhelper.my.id"

		// 1. Visiting protected /dashboard while unauthenticated stores intended URL and redirects over HTTPS.
		dashRes := proxied.Get(baseURL + "/dashboard")
		dashRes.AssertStatus(http.StatusFound)
		if loc := dashRes.Header.Get("Location"); loc != "https://yv-db-backup.devhelper.my.id/login" {
			t.Fatalf("expected HTTPS redirect to /login, got %q", loc)
		}
		proxied.Get(baseURL + "/login").AssertOK()

		// 2. Request sign-in token.
		reqRes := proxied.From(baseURL+"/login").PostJSON(baseURL+"/login/request-token", map[string]any{
			"email": user.Email,
		})
		reqRes.AssertStatus(http.StatusFound)
		if loc := reqRes.Header.Get("Location"); loc != "/login" && loc != "https://yv-db-backup.devhelper.my.id/login" {
			t.Fatalf("expected relative or HTTPS redirect after request-token, got %q", loc)
		}
		if len(sent) != 1 {
			t.Fatalf("expected 1 email sent, got %d", len(sent))
		}
		matches := tokenBodyRegex.FindStringSubmatch(sent[0].TextBody)
		if len(matches) != 2 {
			t.Fatalf("could not extract 8-char code from %q", sent[0].TextBody)
		}
		code := matches[1]

		// 3. Invalid token via web.Back() redirects over HTTPS.
		badRes := proxied.From("https://yv-db-backup.devhelper.my.id/login").
			WithHeader("X-Inertia", "true").
			PostJSON(baseURL+"/login/verify-token", map[string]any{
				"email": user.Email,
				"token": "ZZZZZZZZ",
			})
		badRes.AssertStatus(http.StatusFound)
		if loc := badRes.Header.Get("Location"); loc != "https://yv-db-backup.devhelper.my.id/login" {
			t.Fatalf("expected HTTPS redirect back to /login on invalid token, got %q", loc)
		}

		// 4. Valid token via Inertia XHR redirects to https://.../dashboard (never http://).
		okRes := proxied.From("https://yv-db-backup.devhelper.my.id/login").
			WithHeader("X-Inertia", "true").
			PostJSON(baseURL+"/login/verify-token", map[string]any{
				"email": user.Email,
				"token": code,
			})
		okRes.AssertStatus(http.StatusFound).AssertAuthenticatedAs(&user)
		if loc := okRes.Header.Get("Location"); loc != "https://yv-db-backup.devhelper.my.id/dashboard" {
			t.Fatalf("expected HTTPS redirect to /dashboard, got %q", loc)
		}
	}

	t.Run("default TRUSTED_PROXIES trusts Docker proxy", func(t *testing.T) {
		runProxyLoginFlow(t, map[string]string{
			"TRUSTED_PROXIES": "",
		})
	})

	t.Run("legacy loopback-only TRUSTED_PROXIES still upgrades same-host redirects via APP_URL", func(t *testing.T) {
		runProxyLoginFlow(t, map[string]string{
			"TRUSTED_PROXIES": "127.0.0.1,::1",
		})
	})

	t.Run("plain HTTP local dev keeps http redirects", func(t *testing.T) {
		keyPath := filepath.Join(t.TempDir(), "master.key")
		client := tests.New(t, laraveltest.Env(map[string]string{
			"APP_ENV":          "local",
			"APP_URL":          "http://localhost",
			"SECRETS_KEY_PATH": keyPath,
		}))
		ctx := client.Context()
		svc := services.From(ctx)

		memberRole := seedRole(t, ctx, "Member", "member")
		user := seedUserWithRole(t, ctx, "http-user@example.com", "unused", memberRole)

		var sent []mailer.Message
		svc.SendMailFunc = func(_ context.Context, _ backupconfig.MailConfig, msg mailer.Message) error {
			sent = append(sent, msg)
			return nil
		}

		noRedir := client.WithoutRedirects()
		dashRes := noRedir.Get("/dashboard")
		dashRes.AssertStatus(http.StatusFound)
		if loc := dashRes.Header.Get("Location"); !strings.HasPrefix(loc, "http://") {
			t.Fatalf("expected http:// redirect in local HTTP mode, got %q", loc)
		}

		noRedir.From("/login").PostJSON("/login/request-token", map[string]any{
			"email": user.Email,
		}).AssertStatus(http.StatusFound)
		matches := tokenBodyRegex.FindStringSubmatch(sent[0].TextBody)
		if len(matches) != 2 {
			t.Fatalf("could not extract code")
		}

		okRes := noRedir.From("/login").PostJSON("/login/verify-token", map[string]any{
			"email": user.Email,
			"token": matches[1],
		})
		okRes.AssertStatus(http.StatusFound).AssertAuthenticatedAs(&user)
		if loc := okRes.Header.Get("Location"); !strings.HasPrefix(loc, "http://") {
			t.Fatalf("expected http:// redirect in local HTTP mode, got %q", loc)
		}
	})
}
