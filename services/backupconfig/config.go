package backupconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
)

type DestinationConfig struct {
	Class string `json:"class"`
	Disk  string `json:"disk"`
	Path  string `json:"path"`
}

type SFTPConfig struct {
	Host          string
	Port          int
	Username      string
	Password      string
	PrivateKey    string // File path (legacy .env)
	PrivateKeyPEM string // Raw PEM content (decrypted from DB)
	Passphrase    string // Optional private key passphrase
	KeyOnly       bool   // Disallow password authentication (enforced for DB destinations)
	Root          string
	Timeout       time.Duration
}

type CompressionConfig struct {
	Method string
	Level  int
}

type DeliveryConfig struct {
	MaxAttempts      int
	RetryBaseSeconds int
	RetryMaxSeconds  int
	StuckAfter       time.Duration
}

type MembersConfig struct {
	CanLock   bool
	CanUnlock bool
}

type CleanupStrategy struct {
	KeepAllDays     int
	KeepDailyDays   int
	KeepWeeklyWeeks int
	KeepMonthlyMths int
	KeepYearlyYears int
}

type MailConfig struct {
	Host        string
	Port        int
	Username    string
	Password    string
	Encryption  string // tls | ssl | none
	FromAddress string
	FromName    string
}

type TurnstileConfig struct {
	Enabled   bool
	SiteKey   string
	SecretKey string
	VerifyURL string
}

type LoginAuthConfig struct {
	TokenTTLMinutes       int
	ResendCooldownSeconds int
}

type UpdateConfig struct {
	Enabled     bool
	GitHubRepo  string
	GitHubToken string
	APIBaseURL  string
}

type Config struct {
	Destinations    []DestinationConfig
	SFTP            SFTPConfig
	Compression     CompressionConfig
	Delivery        DeliveryConfig
	Members         MembersConfig
	CleanupStrategy CleanupStrategy
	Mail            MailConfig
	Turnstile       TurnstileConfig
	LoginAuth       LoginAuthConfig
	Update          UpdateConfig
	LayoutStyle     string
	DefaultLocale   string
	SecretsKeyPath  string
}

func Load(env *config.Env, basePath string) Config {
	isProd := strings.EqualFold(env.String("APP_ENV", "local"), "production")
	defaultBaseRetry := 1
	if isProd {
		defaultBaseRetry = 60
	}

	var dests []DestinationConfig
	rawDests := strings.TrimSpace(env.String("BACKUP_DESTINATIONS", "[]"))
	if rawDests != "" {
		_ = json.Unmarshal([]byte(rawDests), &dests)
	}
	for i := range dests {
		if strings.TrimSpace(dests[i].Path) == "" {
			dests[i].Path = "database-backups"
		}
	}

	privKeyPath := strings.TrimSpace(env.String("SFTP_PRIVATE_KEY", ""))
	if privKeyPath != "" && !filepath.IsAbs(privKeyPath) {
		storageDir := filepath.Join(basePath, "storage")
		if info, err := os.Stat(filepath.Join(storageDir, privKeyPath)); err == nil && !info.IsDir() {
			privKeyPath = filepath.Join(storageDir, privKeyPath)
		} else {
			privKeyPath = filepath.Join(basePath, privKeyPath)
		}
	}

	sftpPort := intEnv(env, "SFTP_PORT", 22)
	if sftpPort < 1 || sftpPort > 65535 {
		sftpPort = 22
	}

	maxAttempts := intEnv(env, "BACKUP_DELIVERY_MAX_ATTEMPTS", 5)
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	retryBase := intEnv(env, "BACKUP_DELIVERY_RETRY_BASE_SECONDS", defaultBaseRetry)
	if retryBase < 1 {
		retryBase = 1
	}
	retryMax := intEnv(env, "BACKUP_DELIVERY_RETRY_MAX_SECONDS", 3600)
	if retryMax < retryBase {
		retryMax = retryBase
	}
	stuckMins := intEnv(env, "BACKUP_STUCK_AFTER_MINUTES", 120)
	if stuckMins < 1 {
		stuckMins = 1
	}

	compressionMethod := strings.ToLower(strings.TrimSpace(env.String("DB_DUMP_COMPRESSION_METHOD", "gzip")))
	if compressionMethod != "none" && compressionMethod != "gzip" && compressionMethod != "gzipstream" {
		compressionMethod = "gzip"
	}
	if compressionMethod == "gzipstream" {
		compressionMethod = "gzip"
	}
	compressionLevel := intEnv(env, "DB_DUMP_COMPRESSION_LEVEL", 6)
	if compressionLevel < 0 || compressionLevel > 9 {
		compressionLevel = 6
	}

	layout := strings.ToLower(strings.TrimSpace(env.String("SYSTEM_UI_LAYOUT", "sidebar")))
	if layout != "header" {
		layout = "sidebar"
	}

	locale := strings.ToLower(strings.TrimSpace(env.String("APP_LOCALE", "en")))
	if locale != "id" {
		locale = "en"
	}

	mailPort := intEnv(env, "MAIL_PORT", 587)
	if mailPort < 1 || mailPort > 65535 {
		mailPort = 587
	}
	rawMailEnc := strings.TrimSpace(env.String("MAIL_ENCRYPTION", ""))
	if rawMailEnc == "" {
		rawMailEnc = strings.TrimSpace(env.String("MAIL_SCHEME", ""))
	}
	mailEnc := strings.ToLower(rawMailEnc)
	switch mailEnc {
	case "", "null", "none", "smtp":
		if mailPort == 465 {
			mailEnc = "ssl"
		} else if mailPort == 587 && rawMailEnc == "" {
			mailEnc = "tls"
		} else {
			mailEnc = "none"
		}
	case "smtps", "ssl":
		mailEnc = "ssl"
	case "tls", "starttls":
		mailEnc = "tls"
	default:
		mailEnc = "tls"
	}

	tokenTTL := intEnv(env, "AUTH_LOGIN_TOKEN_TTL_MINUTES", 10)
	if tokenTTL < 1 {
		tokenTTL = 10
	}
	resendCooldown := intEnv(env, "AUTH_LOGIN_RESEND_COOLDOWN_SECONDS", 60)
	if resendCooldown < 5 {
		resendCooldown = 60
	}

	return Config{
		Destinations: dests,
		SFTP: SFTPConfig{
			Host:       strings.TrimSpace(env.String("SFTP_HOST", "")),
			Port:       sftpPort,
			Username:   strings.TrimSpace(env.String("SFTP_USERNAME", "")),
			Password:   env.String("SFTP_PASSWORD", ""),
			PrivateKey: privKeyPath,
			Root:       strings.TrimSpace(env.String("SFTP_ROOT", "/backups")),
			Timeout:    30 * time.Second,
		},
		Compression: CompressionConfig{
			Method: compressionMethod,
			Level:  compressionLevel,
		},
		Delivery: DeliveryConfig{
			MaxAttempts:      maxAttempts,
			RetryBaseSeconds: retryBase,
			RetryMaxSeconds:  retryMax,
			StuckAfter:       time.Duration(stuckMins) * time.Minute,
		},
		Members: MembersConfig{
			CanLock:   boolEnv(env, "BACKUP_MEMBERS_CAN_LOCK", false),
			CanUnlock: boolEnv(env, "BACKUP_MEMBERS_CAN_UNLOCK", false),
		},
		CleanupStrategy: CleanupStrategy{
			KeepAllDays:     intEnv(env, "BACKUP_CLEANUP_KEEP_ALL_DAYS", 7),
			KeepDailyDays:   intEnv(env, "BACKUP_CLEANUP_KEEP_DAILY_DAYS", 16),
			KeepWeeklyWeeks: intEnv(env, "BACKUP_CLEANUP_KEEP_WEEKLY_WEEKS", 8),
			KeepMonthlyMths: intEnv(env, "BACKUP_CLEANUP_KEEP_MONTHLY_MONTHS", 4),
			KeepYearlyYears: intEnv(env, "BACKUP_CLEANUP_KEEP_YEARLY_YEARS", 2),
		},
		Mail: MailConfig{
			Host:        cleanNullableEnv(env.String("MAIL_HOST", "")),
			Port:        mailPort,
			Username:    cleanNullableEnv(env.String("MAIL_USERNAME", "")),
			Password:    cleanNullableEnv(env.String("MAIL_PASSWORD", "")),
			Encryption:  mailEnc,
			FromAddress: cleanNullableEnv(env.String("MAIL_FROM_ADDRESS", "")),
			FromName:    firstNonEmptyStr(cleanNullableEnv(env.String("MAIL_FROM_NAME", "")), cleanNullableEnv(env.String("APP_NAME", "DB Dumper"))),
		},
		Turnstile: TurnstileConfig{
			Enabled:   boolEnv(env, "TURNSTILE_ENABLED", false),
			SiteKey:   strings.TrimSpace(env.String("TURNSTILE_SITE_KEY", "")),
			SecretKey: strings.TrimSpace(env.String("TURNSTILE_SECRET_KEY", "")),
			VerifyURL: strings.TrimSpace(env.String("TURNSTILE_VERIFY_URL", "https://challenges.cloudflare.com/turnstile/v0/siteverify")),
		},
		LoginAuth: LoginAuthConfig{
			TokenTTLMinutes:       tokenTTL,
			ResendCooldownSeconds: resendCooldown,
		},
		Update: UpdateConfig{
			Enabled:     !strings.EqualFold(env.String("APP_ENV", "local"), "local") && boolEnv(env, "UPDATE_ENABLED", true),
			GitHubRepo:  firstNonEmptyStr(strings.TrimSpace(env.String("UPDATE_GITHUB_REPO", "")), "shadowbane/mysql-dumper-go"),
			GitHubToken: cleanNullableEnv(env.String("UPDATE_GITHUB_TOKEN", "")),
			APIBaseURL:  firstNonEmptyStr(strings.TrimSpace(env.String("UPDATE_API_BASE_URL", "")), "https://api.github.com"),
		},
		LayoutStyle:    layout,
		DefaultLocale:  locale,
		SecretsKeyPath: strings.TrimSpace(env.String("SECRETS_KEY_PATH", "")),
	}
}

func (d DeliveryConfig) BackoffDurations() []time.Duration {
	if d.MaxAttempts <= 1 {
		return nil
	}
	delays := make([]time.Duration, 0, d.MaxAttempts-1)
	for i := 0; i < d.MaxAttempts-1; i++ {
		mult := 1 << i
		if i > 20 {
			mult = 1 << 20
		}
		sec := d.RetryBaseSeconds * mult
		if sec > d.RetryMaxSeconds || sec <= 0 {
			sec = d.RetryMaxSeconds
		}
		delays = append(delays, time.Duration(sec)*time.Second)
	}
	return delays
}

func intEnv(env *config.Env, key string, fallback int) int {
	raw := strings.TrimSpace(env.String(key, ""))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func cleanNullableEnv(raw string) string {
	v := strings.TrimSpace(raw)
	if strings.EqualFold(v, "null") {
		return ""
	}
	return v
}

func firstNonEmptyStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func boolEnv(env *config.Env, key string, fallback bool) bool {
	raw := strings.ToLower(strings.TrimSpace(env.String(key, "")))
	switch raw {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	default:
		return fallback
	}
}
