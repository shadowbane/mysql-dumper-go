package main

import (
	"bufio"
	"os"
	"strings"

	laravel "go.laravel.com"

	"app/bootstrap"
)

func main() {
	envVars := readDotEnv(".env")
	normalizePHPLogChannel(envVars)
	normalizePHPMailMailer(envVars)
	normalizePHPSessionPrefix(envVars)
	laravel.Run(bootstrap.Options())
}

// normalizePHPLogChannel bridges PHP-only LOG_CHANNEL values (like "stack" or "single")
// so an unmodified Laravel PHP .env boots cleanly under go.laravel.com.
func normalizePHPLogChannel(dotEnv map[string]string) {
	if v := strings.TrimSpace(os.Getenv("LOG_CHANNEL")); v != "" {
		if !validGoLogChannels(v) {
			_ = os.Setenv("LOG_CHANNEL", "stderr,daily")
		}
		return
	}

	if v, ok := dotEnv["LOG_CHANNEL"]; ok && !validGoLogChannels(v) {
		_ = os.Setenv("LOG_CHANNEL", "stderr,daily")
	}
}

// normalizePHPSessionPrefix derives PHPSESSION_KEY_PREFIX from REDIS_PREFIX + Str::slug(APP_NAME)-cache-
// when the PHP .env sets REDIS_PREFIX and omits both CACHE_PREFIX and PHPSESSION_KEY_PREFIX.
func normalizePHPSessionPrefix(dotEnv map[string]string) {
	lookup := func(key string) (string, bool) {
		if v, ok := os.LookupEnv(key); ok {
			return v, true
		}
		v, ok := dotEnv[key]
		return v, ok
	}

	if _, ok := lookup("PHPSESSION_KEY_PREFIX"); ok {
		return
	}
	if _, ok := lookup("CACHE_PREFIX"); ok {
		return
	}
	redisPrefix, ok := lookup("REDIS_PREFIX")
	if !ok {
		return
	}
	appName, ok := lookup("APP_NAME")
	if !ok || strings.TrimSpace(appName) == "" {
		appName = "laravel"
	}
	_ = os.Setenv("PHPSESSION_KEY_PREFIX", redisPrefix+bootstrap.PHPSlug(appName)+"-cache-")
}

func readDotEnv(envPath string) map[string]string {
	vars := map[string]string{}
	f, err := os.Open(envPath)
	if err != nil {
		return vars
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		val := strings.Trim(strings.TrimSpace(v), `"'`)
		vars[key] = val
	}
	return vars
}

// normalizePHPMailMailer maps PHP-only MAIL_MAILER values (such as "smtp")
// to "log" for go.laravel.com's built-in mail config validator, while our own
// services/mailer package reads MAIL_HOST/MAIL_PORT/etc. directly for SMTP.
func normalizePHPMailMailer(dotEnv map[string]string) {
	if v := strings.TrimSpace(os.Getenv("MAIL_MAILER")); v != "" {
		if !validGoMailer(v) {
			_ = os.Setenv("MAIL_MAILER", "log")
		}
		return
	}
	if v, ok := dotEnv["MAIL_MAILER"]; ok && !validGoMailer(v) {
		_ = os.Setenv("MAIL_MAILER", "log")
	}
}

func validGoMailer(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "failover", "log", "resend", "ses":
		return true
	default:
		return false
	}
}

func validGoLogChannels(raw string) bool {
	if raw == "" {
		return true
	}
	for part := range strings.SplitSeq(raw, ",") {
		switch strings.TrimSpace(part) {
		case "stderr", "stdout", "daily", "laravel-cloud-socket":
		default:
			return false
		}
	}
	return true
}
