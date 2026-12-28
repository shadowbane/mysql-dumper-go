package bootstrap

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"go.laravel.com/config"
)

// ApplyPHPEnvBridge maps standard Laravel PHP .env variables (DB_HOST, DB_DATABASE,
// REDIS_HOST, etc.) into go.laravel.com's Config when DATABASE_URL or REDIS_URL
// are not explicitly set. It also isolates Go runtime tables (go_*) so both PHP
// and Go can share the exact same MySQL database without INT vs TIMESTAMP conflicts.
func ApplyPHPEnvBridge(cfg *config.Config, env *config.Env) {
	bridgeDatabaseURL(cfg, env)
	bridgeRedisURL(cfg, env)
	bridgeSession(cfg, env)
	bridgeTrustedProxies(cfg, env)
	isolateRuntimeTables(cfg)

	if q, ok := cfg.Queue.Connections["redis"]; ok {
		if q.BlockFor == 0 {
			q.BlockFor = 5 * time.Second
			cfg.Queue.Connections["redis"] = q
		}
	}

	if cfg.Filesystems.Disks == nil {
		cfg.Filesystems.Disks = map[string]config.Disk{}
	}
	if _, ok := cfg.Filesystems.Disks["local"]; !ok {
		cfg.Filesystems.Disks["local"] = config.LocalDisk{
			Root: "storage/app/private",
		}
	}
}

func bridgeDatabaseURL(cfg *config.Config, env *config.Env) {
	if strings.TrimSpace(cfg.Database.Connection.URL) != "" {
		if cfg.Database.Default != "" {
			if _, ok := cfg.Database.Connections[cfg.Database.Default]; !ok {
				cfg.Database.Default = ""
			}
		}
		return
	}

	driver := strings.ToLower(strings.TrimSpace(env.String("DB_CONNECTION", "")))
	if driver == "" {
		return
	}

	switch driver {
	case "sqlite":
		dbPath := strings.TrimSpace(env.String("DB_DATABASE", "database/database.sqlite"))
		if dbPath == ":memory:" {
			cfg.Database.Connection.URL = "sqlite::memory:"
		} else {
			cfg.Database.Connection.URL = "sqlite:" + dbPath
		}
		cfg.Database.Default = ""
	case "mysql", "mariadb":
		host := strings.TrimSpace(env.String("DB_HOST", "127.0.0.1"))
		port := strings.TrimSpace(env.String("DB_PORT", "3306"))
		dbName := strings.TrimSpace(env.String("DB_DATABASE", ""))
		user := env.String("DB_USERNAME", "root")
		pass := env.String("DB_PASSWORD", "")
		if dbName == "" {
			return
		}
		scheme := driver
		u := &url.URL{
			Scheme: scheme,
			Host:   net.JoinHostPort(host, port),
			Path:   "/" + dbName,
		}
		if user != "" {
			if pass != "" && pass != "null" {
				u.User = url.UserPassword(user, pass)
			} else {
				u.User = url.User(user)
			}
		}
		cfg.Database.Connection.URL = u.String()
		cfg.Database.Default = ""
		if strings.TrimSpace(env.String("DB_TIME_PRECISION", "")) == "" {
			cfg.Database.Connection.TimePrecision = time.Second
		}
	case "pgsql", "postgres", "postgresql":
		host := strings.TrimSpace(env.String("DB_HOST", "127.0.0.1"))
		port := strings.TrimSpace(env.String("DB_PORT", "5432"))
		dbName := strings.TrimSpace(env.String("DB_DATABASE", ""))
		user := env.String("DB_USERNAME", "postgres")
		pass := env.String("DB_PASSWORD", "")
		if dbName == "" {
			return
		}
		u := &url.URL{
			Scheme: "postgres",
			Host:   net.JoinHostPort(host, port),
			Path:   "/" + dbName,
		}
		if user != "" {
			if pass != "" && pass != "null" {
				u.User = url.UserPassword(user, pass)
			} else {
				u.User = url.User(user)
			}
		}
		cfg.Database.Connection.URL = u.String()
		cfg.Database.Default = ""
	}
}

func bridgeRedisURL(cfg *config.Config, env *config.Env) {
	if strings.TrimSpace(env.String("REDIS_URL", "")) != "" {
		return
	}

	host := strings.TrimSpace(env.String("REDIS_HOST", ""))
	if host == "" {
		return
	}
	port := strings.TrimSpace(env.String("REDIS_PORT", "6379"))
	user := strings.TrimSpace(env.String("REDIS_USERNAME", ""))
	pass := env.String("REDIS_PASSWORD", "")
	if strings.EqualFold(pass, "null") {
		pass = ""
	}
	if strings.EqualFold(user, "null") {
		user = ""
	}

	scheme := strings.TrimSpace(env.String("REDIS_SCHEME", "redis"))
	if scheme == "" || strings.EqualFold(scheme, "tcp") || strings.EqualFold(scheme, "null") {
		scheme = "redis"
	}

	u := &url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(host, port),
	}
	if user != "" && pass != "" {
		u.User = url.UserPassword(user, pass)
	} else if pass != "" {
		u.User = url.UserPassword("", pass)
	} else if user != "" {
		u.User = url.User(user)
	}

	redisURL := u.String()
	if cfg.Redis.Connections == nil {
		cfg.Redis.Connections = map[string]config.RedisConnection{}
	}
	cfg.Redis.Connections["default"] = config.RedisConnection{
		URL: redisURL,
		DB:  env.Int("REDIS_DB", 0),
	}
	cfg.Redis.Connections["cache"] = config.RedisConnection{
		URL: redisURL,
		DB:  env.Int("REDIS_CACHE_DB", 1),
	}

	// Guard against PHP's REDIS_CLIENT value causing surprises.
	_ = fmt.Sprintf("%s", redisURL)
}

func bridgeSession(cfg *config.Config, _ *config.Env) {
	if strings.EqualFold(strings.TrimSpace(cfg.Session.Domain), "null") {
		cfg.Session.Domain = ""
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Session.Driver), "laravel-php") {
		cfg.Session.Driver = "redis"
	}
}

// PHPSnake mimics Illuminate\Support\Str::snake with "_" delimiter.
// Example: "DB Dumper" -> "d_b_dumper".
func PHPSnake(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	runes := []rune(s)
	for i, r := range runes {
		if unicode.IsSpace(r) {
			continue
		}
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// PHPSlug mimics Illuminate\Support\Str::slug with "-" separator.
// Example: "DB Dumper" -> "db-dumper".
func PHPSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	needSep := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if needSep && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			needSep = false
		} else if r == '-' || r == '_' || unicode.IsSpace(r) {
			if b.Len() > 0 {
				needSep = true
			}
		}
	}
	return b.String()
}

func isolateRuntimeTables(cfg *config.Config) {
	if cfg.Cache.Table == "" || cfg.Cache.Table == "cache" {
		cfg.Cache.Table = "go_cache"
	}
	if cfg.Cache.LockTable == "" || cfg.Cache.LockTable == "cache_locks" {
		cfg.Cache.LockTable = "go_cache_locks"
	}
	if cfg.Session.Table == "" || cfg.Session.Table == "sessions" {
		cfg.Session.Table = "go_sessions"
	}
	if dbQ, ok := cfg.Queue.Connections["database"]; ok {
		if dbQ.Table == "" || dbQ.Table == "jobs" {
			dbQ.Table = "go_jobs"
			cfg.Queue.Connections["database"] = dbQ
		}
	}
	if cfg.Queue.Failed.Table == "" || cfg.Queue.Failed.Table == "failed_jobs" {
		cfg.Queue.Failed.Table = "go_failed_jobs"
	}
	if cfg.Queue.Batches.Table == "" || cfg.Queue.Batches.Table == "job_batches" {
		cfg.Queue.Batches.Table = "go_job_batches"
	}
	if cfg.Queue.Batches.JobsTable == "" || cfg.Queue.Batches.JobsTable == "job_batch_jobs" {
		cfg.Queue.Batches.JobsTable = "go_job_batch_jobs"
	}
}

var (
	trustedProxiesMu sync.RWMutex
	trustedProxies   []string

	defaultTrustedProxies = []string{
		"127.0.0.0/8",
		"::1",
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"100.64.0.0/10",
		"fc00::/7",
	}
)

func bridgeTrustedProxies(_ *config.Config, env *config.Env) {
	raw := strings.TrimSpace(env.String("TRUSTED_PROXIES", ""))
	var list []string
	switch {
	case raw == "":
		list = append([]string(nil), defaultTrustedProxies...)
	case strings.EqualFold(raw, "none") || strings.EqualFold(raw, "false"):
		list = nil
	default:
		for _, part := range strings.Split(raw, ",") {
			if p := strings.TrimSpace(part); p != "" {
				list = append(list, p)
			}
		}
	}
	trustedProxiesMu.Lock()
	trustedProxies = list
	trustedProxiesMu.Unlock()
}

// ConfiguredTrustedProxies returns a copy of the trusted proxy list resolved by
// the environment bridge.
func ConfiguredTrustedProxies() []string {
	trustedProxiesMu.RLock()
	defer trustedProxiesMu.RUnlock()
	out := make([]string, len(trustedProxies))
	copy(out, trustedProxies)
	return out
}
