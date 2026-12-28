package bootstrap_test

import (
	"slices"
	"testing"
	"time"

	"go.laravel.com/config"

	"app/bootstrap"
)

func TestApplyPHPEnvBridgeBuildsMySQLAndRedisURLsAndIsolatesTables(t *testing.T) {
	env := config.NewEnv(map[string]string{
		"DB_CONNECTION":  "mysql",
		"DB_HOST":        "127.0.0.1",
		"DB_PORT":        "3307",
		"DB_DATABASE":    "backups_prod",
		"DB_USERNAME":    "dumper",
		"DB_PASSWORD":    "p@ss:word/1",
		"REDIS_HOST":     "10.0.0.5",
		"REDIS_PORT":     "6380",
		"REDIS_PASSWORD": "null",
		"REDIS_DB":       "2",
		"REDIS_CACHE_DB": "3",
	})

	cfg := &config.Config{
		Database: config.Database{Default: "mysql"},
		Queue: config.Queue{
			Connections: map[string]config.QueueConnection{
				"database": {Driver: "database", Table: "jobs"},
				"redis":    {Driver: "redis"},
			},
		},
		Cache:   config.Cache{Table: "cache", LockTable: "cache_locks"},
		Session: config.Session{Table: "sessions"},
	}

	bootstrap.ApplyPHPEnvBridge(cfg, env)

	if cfg.Database.Default != "" {
		t.Fatalf("expected cfg.Database.Default to be cleared, got %q", cfg.Database.Default)
	}
	wantDB := "mysql://dumper:p%40ss%3Aword%2F1@127.0.0.1:3307/backups_prod"
	if cfg.Database.Connection.URL != wantDB {
		t.Fatalf("got DB URL %q, want %q", cfg.Database.Connection.URL, wantDB)
	}
	if cfg.Database.Connection.TimePrecision != time.Second {
		t.Fatalf("expected time.Second precision, got %v", cfg.Database.Connection.TimePrecision)
	}
	if cfg.Redis.Connections["default"].URL != "redis://10.0.0.5:6380" {
		t.Fatalf("unexpected redis URL: %q", cfg.Redis.Connections["default"].URL)
	}
	if cfg.Redis.Connections["default"].DB != 2 || cfg.Redis.Connections["cache"].DB != 3 {
		t.Fatalf("unexpected redis DB numbers: %+v", cfg.Redis.Connections)
	}
	if cfg.Cache.Table != "go_cache" || cfg.Cache.LockTable != "go_cache_locks" {
		t.Fatalf("expected isolated cache tables, got %q / %q", cfg.Cache.Table, cfg.Cache.LockTable)
	}
	if cfg.Session.Table != "go_sessions" {
		t.Fatalf("expected isolated session table, got %q", cfg.Session.Table)
	}
	if cfg.Queue.Connections["database"].Table != "go_jobs" {
		t.Fatalf("expected isolated jobs table, got %q", cfg.Queue.Connections["database"].Table)
	}
	if cfg.Queue.Failed.Table != "go_failed_jobs" || cfg.Queue.Batches.Table != "go_job_batches" || cfg.Queue.Batches.JobsTable != "go_job_batch_jobs" {
		t.Fatalf("expected isolated queue metadata tables, got failed=%q batches=%q batchJobs=%q",
			cfg.Queue.Failed.Table, cfg.Queue.Batches.Table, cfg.Queue.Batches.JobsTable)
	}
}

func TestPHPSnakeAndPHPSlugMatchLaravelPHP(t *testing.T) {
	if got := bootstrap.PHPSnake("DB Dumper"); got != "d_b_dumper" {
		t.Fatalf("PHPSnake(DB Dumper) = %q, want %q", got, "d_b_dumper")
	}
	if got := bootstrap.PHPSlug("DB Dumper"); got != "db-dumper" {
		t.Fatalf("PHPSlug(DB Dumper) = %q, want %q", got, "db-dumper")
	}
	if got := bootstrap.PHPSnake("Laravel"); got != "laravel" {
		t.Fatalf("PHPSnake(Laravel) = %q, want %q", got, "laravel")
	}
	if got := bootstrap.PHPSlug("My App_Prod 2"); got != "my-app-prod-2" {
		t.Fatalf("PHPSlug(My App_Prod 2) = %q, want %q", got, "my-app-prod-2")
	}
}

func TestApplyPHPEnvBridgeSessionDefaults(t *testing.T) {
	env := config.NewEnv(map[string]string{
		"APP_NAME":       "DB Dumper",
		"SESSION_DRIVER": "redis",
		"SESSION_DOMAIN": "null",
	})
	cfg := &config.Config{
		Session: config.Session{
			Driver: "redis",
			Domain: "null",
			Cookie: "go_default_session",
		},
	}

	bootstrap.ApplyPHPEnvBridge(cfg, env)

	if cfg.Session.Driver != "redis" {
		t.Fatalf("expected driver redis, got %q", cfg.Session.Driver)
	}
	if cfg.Session.Domain != "" {
		t.Fatalf("expected empty domain when PHP sets null, got %q", cfg.Session.Domain)
	}

	// Legacy SESSION_DRIVER=laravel-php falls back cleanly to redis.
	envLegacy := config.NewEnv(map[string]string{
		"SESSION_DRIVER": "laravel-php",
	})
	cfgLegacy := &config.Config{
		Session: config.Session{
			Driver: "laravel-php",
		},
	}
	bootstrap.ApplyPHPEnvBridge(cfgLegacy, envLegacy)
	if cfgLegacy.Session.Driver != "redis" {
		t.Fatalf("expected legacy laravel-php driver to map to redis, got %q", cfgLegacy.Session.Driver)
	}
}

func TestApplyPHPEnvBridgeTrustedProxiesDefaultsAndOverrides(t *testing.T) {
	wantDefaults := []string{
		"127.0.0.0/8",
		"::1",
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"100.64.0.0/10",
		"fc00::/7",
	}

	for _, appEnv := range []config.Environment{config.Production, config.Local} {
		cfg := &config.Config{App: config.App{Env: appEnv}}
		bootstrap.ApplyPHPEnvBridge(cfg, config.NewEnv(nil))
		if got := bootstrap.ConfiguredTrustedProxies(); !slices.Equal(got, wantDefaults) {
			t.Fatalf("APP_ENV=%s unset TRUSTED_PROXIES = %v, want %v", appEnv, got, wantDefaults)
		}
	}

	for _, optOut := range []string{"none", "NONE", "false"} {
		cfg := &config.Config{App: config.App{Env: config.Production}}
		bootstrap.ApplyPHPEnvBridge(cfg, config.NewEnv(map[string]string{"TRUSTED_PROXIES": optOut}))
		if got := bootstrap.ConfiguredTrustedProxies(); len(got) != 0 {
			t.Fatalf("TRUSTED_PROXIES=%q expected empty list, got %v", optOut, got)
		}
	}

	cfgStar := &config.Config{App: config.App{Env: config.Production}}
	bootstrap.ApplyPHPEnvBridge(cfgStar, config.NewEnv(map[string]string{"TRUSTED_PROXIES": "*"}))
	if got := bootstrap.ConfiguredTrustedProxies(); !slices.Equal(got, []string{"*"}) {
		t.Fatalf("TRUSTED_PROXIES=* = %v, want [*]", got)
	}

	cfgCustom := &config.Config{App: config.App{Env: config.Production}}
	bootstrap.ApplyPHPEnvBridge(cfgCustom, config.NewEnv(map[string]string{"TRUSTED_PROXIES": " 10.1.0.0/16 , 192.168.1.10 "}))
	if got := bootstrap.ConfiguredTrustedProxies(); !slices.Equal(got, []string{"10.1.0.0/16", "192.168.1.10"}) {
		t.Fatalf("custom TRUSTED_PROXIES = %v", got)
	}
}
