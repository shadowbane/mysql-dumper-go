package seeders

import (
	"context"
	"encoding/json"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

var All = []laravel.Seeder{
	{Name: "roles", Run: seedRoles, WithoutEvents: true},
	{Name: "menu_items", Run: seedMenuItems, WithoutEvents: true},
	{Name: "settings", Run: SeedSettings, WithoutEvents: true},
}

func seedRoles(ctx context.Context) error {
	descAdmin := "Full access to all data sources, schedules, users, roles, and menu items."
	descMember := "Has limited access to only assigned data sources. Can view assigned data sources, run backup, but cannot create or update any data source."

	roles := []models.Role{
		{Name: "Administrator", Slug: "administrator", Description: &descAdmin},
		{Name: "Member", Slug: "member", Description: &descMember},
	}

	for _, r := range roles {
		count, err := db.Table("roles").WhereEq("slug", r.Slug).Count(ctx)
		if err != nil {
			return err
		}
		if count == 0 {
			if err := model.Create(ctx, &r); err != nil {
				return err
			}
		}
	}
	return nil
}

func seedMenuItems(ctx context.Context) error {
	if err := seedRoles(ctx); err != nil {
		return err
	}

	adminRole, err := model.Query[models.Role]().WhereEq("slug", "administrator").First(ctx)
	if err != nil {
		return err
	}
	memberRole, err := model.Query[models.Role]().WhereEq("slug", "member").First(ctx)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	ptrStr := func(s string) *string { return &s }
	ptrInt := func(i int) *int { return &i }

	type seedEntry struct {
		name       string
		grouping   string
		link       string
		icon       string
		adminRoute bool
		roleIDs    []int64
	}

	entries := []seedEntry{
		{name: "Data Sources", grouping: "Backups", link: "/data-sources", icon: "Database", adminRoute: false, roleIDs: []int64{adminRole.ID, memberRole.ID}},
		{name: "Backup Logs", grouping: "Backups", link: "/backup-logs", icon: "History", adminRoute: false, roleIDs: []int64{adminRole.ID, memberRole.ID}},
		{name: "Schedules", grouping: "Backups", link: "/schedules", icon: "CalendarClock", adminRoute: true, roleIDs: []int64{adminRole.ID}},
		{name: "Destinations", grouping: "Backups", link: "/destinations", icon: "HardDrive", adminRoute: true, roleIDs: []int64{adminRole.ID}},
		{name: "Users", grouping: "Administration", link: "/user", icon: "Users", adminRoute: true, roleIDs: []int64{adminRole.ID}},
		{name: "Roles", grouping: "Administration", link: "/role", icon: "Shield", adminRoute: true, roleIDs: []int64{adminRole.ID}},
		{name: "Menu Items", grouping: "Administration", link: "/menu-item", icon: "ListTree", adminRoute: true, roleIDs: []int64{adminRole.ID}},
		{name: "Queue", grouping: "Administration", link: "/queue", icon: "Activity", adminRoute: true, roleIDs: []int64{adminRole.ID}},
		{name: "Audit Logs", grouping: "Administration", link: "/audit-logs", icon: "ScrollText", adminRoute: true, roleIDs: []int64{adminRole.ID}},
		{name: "Settings", grouping: "Administration", link: "/settings", icon: "Settings", adminRoute: true, roleIDs: []int64{adminRole.ID}},
	}

	existingCount, err := db.Table("menu_items").Count(ctx)
	if err != nil {
		return err
	}
	pos := int(existingCount)*2 + 1
	for _, e := range entries {
		exists, err := db.Table("menu_items").WhereEq("link", e.link).WhereNull("deleted_at").Count(ctx)
		if err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		lft := pos
		rgt := pos + 1
		pos += 2
		item := models.MenuItem{
			Name:       e.name,
			Grouping:   ptrStr(e.grouping),
			Type:       ptrStr("internal_link"),
			Link:       ptrStr(e.link),
			Icon:       ptrStr(e.icon),
			Lft:        ptrInt(lft),
			Rgt:        ptrInt(rgt),
			Depth:      ptrInt(0),
			AdminRoute: e.adminRoute,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := model.Create(ctx, &item); err != nil {
			return err
		}
		for _, rid := range e.roleIDs {
			if err := db.Table("menu_item_role").Insert(ctx, db.Values{
				"menu_item_id": item.ID,
				"role_id":      rid,
			}); err != nil {
				return err
			}
		}
	}

	return nil
}

func SeedSettings(ctx context.Context) error {
	now := time.Now().UTC()
	ptrStr := func(s string) *string { return &s }

	type seedDef struct {
		key   string
		name  string
		desc  string
		value string
		field models.FieldDefinition
	}

	compressionLevels := map[string]string{
		"0": "0 - No compression",
		"1": "1 - Fastest",
		"2": "2",
		"3": "3",
		"4": "4",
		"5": "5",
		"6": "6 - Default",
		"7": "7",
		"8": "8 - High",
		"9": "9 - Best compression",
	}

	defs := []seedDef{
		{
			key: "backup.members.can_lock", name: "Members Can Lock Backups",
			desc: "Allow Member role users to lock backup logs for their assigned data sources.", value: "0",
			field: models.FieldDefinition{Name: "value", Label: "Members Can Lock Backups", Type: "checkbox"},
		},
		{
			key: "backup.members.can_unlock", name: "Members Can Unlock Backups",
			desc: "Allow Member role users to unlock backup logs for their assigned data sources.", value: "0",
			field: models.FieldDefinition{Name: "value", Label: "Members Can Unlock Backups", Type: "checkbox"},
		},
		{
			key: "backup.compression.method", name: "Dump Compression Method",
			desc: "Compression algorithm used while streaming MySQL dumps.", value: "gzip",
			field: models.FieldDefinition{Name: "value", Label: "Compression Method", Type: "select2_from_array", Options: map[string]string{"gzip": "Gzip (.sql.gz)", "none": "None (.sql)"}},
		},
		{
			key: "backup.compression.level", name: "Dump Compression Level",
			desc: "Gzip compression level from 0 (none) to 9 (smallest archive).", value: "9",
			field: models.FieldDefinition{Name: "value", Label: "Compression Level", Type: "select2_from_array", Options: compressionLevels},
		},
		{
			key: "backup.delivery.max_attempts", name: "Delivery Max Attempts",
			desc: "Maximum upload attempts per destination before marking that destination failed.", value: "5",
			field: models.FieldDefinition{Name: "value", Label: "Max Attempts", Type: "text"},
		},
		{
			key: "backup.delivery.retry_base_seconds", name: "Delivery Retry Base Delay (seconds)",
			desc: "Initial exponential backoff delay in seconds before retrying a failed destination upload.", value: "60",
			field: models.FieldDefinition{Name: "value", Label: "Base Delay (seconds)", Type: "text"},
		},
		{
			key: "backup.delivery.retry_max_seconds", name: "Delivery Retry Max Delay (seconds)",
			desc: "Upper bound in seconds for exponential retry backoff.", value: "3600",
			field: models.FieldDefinition{Name: "value", Label: "Max Delay (seconds)", Type: "text"},
		},
		{
			key: "backup.delivery.stuck_after_minutes", name: "Stuck Backup Threshold (minutes)",
			desc: "Mark backups stuck in Running state as Failed after this many minutes.", value: "120",
			field: models.FieldDefinition{Name: "value", Label: "Stuck After (minutes)", Type: "text"},
		},
		{
			key: "backup.cleanup.keep_all_days", name: "Retention: Keep All Backups (days)",
			desc: "Keep every backup created within this many days.", value: "7",
			field: models.FieldDefinition{Name: "value", Label: "Keep All (days)", Type: "text"},
		},
		{
			key: "backup.cleanup.keep_daily_days", name: "Retention: Keep Daily Backups (days)",
			desc: "Keep one backup per day for this many days.", value: "16",
			field: models.FieldDefinition{Name: "value", Label: "Keep Daily (days)", Type: "text"},
		},
		{
			key: "backup.cleanup.keep_weekly_weeks", name: "Retention: Keep Weekly Backups (weeks)",
			desc: "Keep one backup per week for this many weeks.", value: "8",
			field: models.FieldDefinition{Name: "value", Label: "Keep Weekly (weeks)", Type: "text"},
		},
		{
			key: "backup.cleanup.keep_monthly_months", name: "Retention: Keep Monthly Backups (months)",
			desc: "Keep one backup per month for this many months.", value: "4",
			field: models.FieldDefinition{Name: "value", Label: "Keep Monthly (months)", Type: "text"},
		},
		{
			key: "backup.cleanup.keep_yearly_years", name: "Retention: Keep Yearly Backups (years)",
			desc: "Keep one backup per year for this many years.", value: "2",
			field: models.FieldDefinition{Name: "value", Label: "Keep Yearly (years)", Type: "text"},
		},
		{
			key: "system.ui_layout", name: "UI Layout Style",
			desc: "Default application navigation shell layout.", value: "sidebar",
			field: models.FieldDefinition{Name: "value", Label: "Layout Style", Type: "select2_from_array", Options: map[string]string{"sidebar": "Sidebar", "header": "Top Header"}},
		},
		{
			key: "system.default_locale", name: "Default Language",
			desc: "Fallback language when a user has not selected a personal preference.", value: "en",
			field: models.FieldDefinition{Name: "value", Label: "Language", Type: "select2_from_array", Options: map[string]string{"en": "English", "id": "Bahasa Indonesia"}},
		},
		// SMTP Mail Configuration (falls back to .env MAIL_* until mail.host is set here)
		{
			key: "mail.host", name: "SMTP Host",
			desc: "Hostname of the outgoing SMTP server used to deliver sign-in tokens (leave blank to use .env MAIL_* fallback).", value: "",
			field: models.FieldDefinition{Name: "value", Label: "SMTP Host", Type: "text"},
		},
		{
			key: "mail.port", name: "SMTP Port",
			desc: "SMTP server port (e.g. 587 for STARTTLS, 465 for SSL/TLS, 1025 for local dev).", value: "587",
			field: models.FieldDefinition{Name: "value", Label: "SMTP Port", Type: "text"},
		},
		{
			key: "mail.username", name: "SMTP Username",
			desc: "Username for SMTP authentication (leave empty if unauthenticated).", value: "",
			field: models.FieldDefinition{Name: "value", Label: "SMTP Username", Type: "text"},
		},
		{
			key: "mail.password", name: "SMTP Password",
			desc: "Password or API secret for SMTP authentication (encrypted at rest via ML-KEM-1024).", value: "",
			field: models.FieldDefinition{Name: "value", Label: "SMTP Password", Type: "secret"},
		},
		{
			key: "mail.encryption", name: "SMTP Encryption",
			desc: "Transport security mode used when connecting to the SMTP server.", value: "tls",
			field: models.FieldDefinition{Name: "value", Label: "Encryption", Type: "select2_from_array", Options: map[string]string{"tls": "STARTTLS (Recommended)", "ssl": "SSL / Implicit TLS (Port 465)", "none": "None (Plaintext / Local)"}},
		},
		{
			key: "mail.from_address", name: "Mail From Address",
			desc: "Sender email address shown on outgoing sign-in emails (falls back to .env MAIL_FROM_ADDRESS).", value: "",
			field: models.FieldDefinition{Name: "value", Label: "From Address", Type: "email"},
		},
		{
			key: "mail.from_name", name: "Mail From Name",
			desc: "Sender display name shown on outgoing sign-in emails (falls back to .env MAIL_FROM_NAME).", value: "",
			field: models.FieldDefinition{Name: "value", Label: "From Name", Type: "text"},
		},
		// Passwordless Auth & Cloudflare Turnstile
		{
			key: "auth.turnstile.enabled", name: "Enable Cloudflare Turnstile",
			desc: "Require a Cloudflare Turnstile challenge when requesting an email sign-in token.", value: "0",
			field: models.FieldDefinition{Name: "value", Label: "Enable Cloudflare Turnstile", Type: "checkbox"},
		},
		{
			key: "auth.turnstile.site_key", name: "Turnstile Site Key",
			desc: "Public Cloudflare Turnstile site key embedded on the login page.", value: "",
			field: models.FieldDefinition{Name: "value", Label: "Turnstile Site Key", Type: "text"},
		},
		{
			key: "auth.turnstile.secret_key", name: "Turnstile Secret Key",
			desc: "Private Cloudflare Turnstile secret key used for server-side verification (encrypted via ML-KEM-1024).", value: "",
			field: models.FieldDefinition{Name: "value", Label: "Turnstile Secret Key", Type: "secret"},
		},
		{
			key: "auth.login.token_ttl_minutes", name: "Login Token Expiry (minutes)",
			desc: "How many minutes an emailed 8-character sign-in token remains valid.", value: "10",
			field: models.FieldDefinition{Name: "value", Label: "Expiry (minutes)", Type: "text"},
		},
		{
			key: "auth.login.resend_cooldown_seconds", name: "Login Email Resend Cooldown (seconds)",
			desc: "Minimum wait in seconds before another sign-in email can be sent to the same address.", value: "60",
			field: models.FieldDefinition{Name: "value", Label: "Resend Cooldown (seconds)", Type: "text"},
		},
	}

	for _, d := range defs {
		exists, err := db.Table("settings").WhereEq("key", d.key).Count(ctx)
		if err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		fieldBytes, _ := json.Marshal(d.field)
		rec := models.Setting{
			Key:         d.key,
			Name:        d.name,
			Description: ptrStr(d.desc),
			Value:       ptrStr(d.value),
			Field:       string(fieldBytes),
			IsActive:    true,
			IsOpen:      false,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := model.Create(ctx, &rec); err != nil {
			return err
		}
	}

	return nil
}
