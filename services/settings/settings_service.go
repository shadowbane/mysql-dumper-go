package settings

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/model"

	"app/models"
	"app/services/backupconfig"
	"app/services/secrets"
)

const cacheKey = "app:dynamic_settings:v1"
const cacheTTL = 5 * time.Minute

// Values returns all active settings keyed by setting.key, using Laravel's shared
// cache so updates in serve immediately propagate to queue:work and schedule:work.
func Values(ctx context.Context) map[string]string {
	if cached, ok, err := cache.Get[map[string]string](ctx, cacheKey); err == nil && ok && cached != nil {
		return cached
	}

	rows, err := model.Query[models.Setting]().
		WhereEq("is_active", true).
		Get(ctx)
	if err != nil {
		return map[string]string{}
	}

	out := make(map[string]string, len(rows))
	for _, r := range rows {
		if r.Value != nil {
			out[r.Key] = *r.Value
		}
	}
	_ = cache.Put(ctx, cacheKey, out, cacheTTL)
	return out
}

// Invalidate clears the shared settings cache across all processes.
func Invalidate(ctx context.Context) {
	_ = cache.Forget(ctx, cacheKey)
}

// ResolveConfig overlays active DB settings onto the .env baseline Config.
// Any key missing or blank in the settings table preserves the .env baseline.
func ResolveConfig(ctx context.Context, base backupconfig.Config, vault *secrets.Vault) backupconfig.Config {
	vals := Values(ctx)
	if len(vals) == 0 {
		return base
	}

	cfg := base
	get := func(key string) (string, bool) {
		raw, ok := vals[key]
		if !ok {
			return "", false
		}
		if vault != nil && secrets.IsEncrypted(raw) {
			dec, err := vault.DecryptString(raw)
			if err != nil {
				return "", false
			}
			raw = dec
		}
		return strings.TrimSpace(raw), true
	}

	if v, ok := get("backup.members.can_lock"); ok && v != "" {
		cfg.Members.CanLock = parseBool(v, cfg.Members.CanLock)
	}
	if v, ok := get("backup.members.can_unlock"); ok && v != "" {
		cfg.Members.CanUnlock = parseBool(v, cfg.Members.CanUnlock)
	}

	if v, ok := get("backup.compression.method"); ok && v != "" {
		m := strings.ToLower(v)
		if m == "gzip" || m == "none" {
			cfg.Compression.Method = m
		}
	}
	if v, ok := get("backup.compression.level"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 9 {
			cfg.Compression.Level = n
		}
	}

	if v, ok := get("backup.delivery.max_attempts"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			cfg.Delivery.MaxAttempts = n
		}
	}
	if v, ok := get("backup.delivery.retry_base_seconds"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			cfg.Delivery.RetryBaseSeconds = n
		}
	}
	if v, ok := get("backup.delivery.retry_max_seconds"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= cfg.Delivery.RetryBaseSeconds {
			cfg.Delivery.RetryMaxSeconds = n
		}
	}
	if v, ok := get("backup.delivery.stuck_after_minutes"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			cfg.Delivery.StuckAfter = time.Duration(n) * time.Minute
		}
	}

	if v, ok := get("backup.cleanup.keep_all_days"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			cfg.CleanupStrategy.KeepAllDays = n
		}
	}
	if v, ok := get("backup.cleanup.keep_daily_days"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			cfg.CleanupStrategy.KeepDailyDays = n
		}
	}
	if v, ok := get("backup.cleanup.keep_weekly_weeks"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			cfg.CleanupStrategy.KeepWeeklyWeeks = n
		}
	}
	if v, ok := get("backup.cleanup.keep_monthly_months"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			cfg.CleanupStrategy.KeepMonthlyMths = n
		}
	}
	if v, ok := get("backup.cleanup.keep_yearly_years"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			cfg.CleanupStrategy.KeepYearlyYears = n
		}
	}

	if v, ok := get("system.ui_layout"); ok && (v == "sidebar" || v == "header") {
		cfg.LayoutStyle = v
	}
	if v, ok := get("system.default_locale"); ok && (v == "en" || v == "id") {
		cfg.DefaultLocale = v
	}

	// SMTP mail configuration: falls back completely to .env MAIL_* until mail.host
	// is configured in the settings table (so first-time login works out of the box).
	// mail.password is decrypted via ML-KEM-1024 vault above.
	if dbHost, ok := get("mail.host"); ok && dbHost != "" {
		cfg.Mail.Host = dbHost
		if v, ok := get("mail.port"); ok && v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 65535 {
				cfg.Mail.Port = n
			}
		}
		if v, ok := get("mail.username"); ok && v != "" {
			cfg.Mail.Username = v
		}
		if v, ok := get("mail.password"); ok && v != "" {
			cfg.Mail.Password = v
		}
		if v, ok := get("mail.encryption"); ok && v != "" {
			enc := strings.ToLower(v)
			if enc == "tls" || enc == "ssl" || enc == "none" {
				cfg.Mail.Encryption = enc
			}
		}
	}
	if v, ok := get("mail.from_address"); ok && v != "" {
		cfg.Mail.FromAddress = v
	}
	if v, ok := get("mail.from_name"); ok && v != "" {
		cfg.Mail.FromName = v
	}

	// Cloudflare Turnstile protection: falls back to .env TURNSTILE_* until
	// auth.turnstile.site_key is configured in the settings table.
	// auth.turnstile.secret_key is decrypted via ML-KEM-1024 above.
	if dbSiteKey, ok := get("auth.turnstile.site_key"); ok && dbSiteKey != "" {
		cfg.Turnstile.SiteKey = dbSiteKey
		if v, ok := get("auth.turnstile.secret_key"); ok && v != "" {
			cfg.Turnstile.SecretKey = v
		}
		if v, ok := get("auth.turnstile.enabled"); ok && v != "" {
			cfg.Turnstile.Enabled = parseBool(v, cfg.Turnstile.Enabled)
		}
	} else if v, ok := get("auth.turnstile.enabled"); ok && parseBool(v, false) {
		cfg.Turnstile.Enabled = true
	}

	// Passwordless login token & resend rate-limit settings.
	if v, ok := get("auth.login.token_ttl_minutes"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 60 {
			cfg.LoginAuth.TokenTTLMinutes = n
		}
	}
	if v, ok := get("auth.login.resend_cooldown_seconds"); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 5 && n <= 600 {
			cfg.LoginAuth.ResendCooldownSeconds = n
		}
	}

	return cfg
}

func parseBool(raw string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
