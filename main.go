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
	normalizePHPGelfEnabled(envVars)
	normalizePHPLogChannel(envVars)
	normalizePHPMailMailer(envVars)
	laravel.Run(bootstrap.Options())
}

// normalizePHPGelfEnabled enforces Laravel PHP's channel/stack gating: GELF
// is active only when LOG_CHANNEL includes "gelf", or when LOG_CHANNEL is
// "stack" (or empty, PHP's default) and LOG_STACK includes "gelf". When
// inactive, GELF_LOGGER_ENABLED is forced to "false" regardless of its
// configured value; when active, GELF_LOGGER_ENABLED is left untouched so an
// explicit "false" still disables it and unset falls through to the package
// default of true. Must run before normalizePHPLogChannel mutates LOG_CHANNEL.
func normalizePHPGelfEnabled(dotEnv map[string]string) {
	logChannel := effectiveEnv(dotEnv, "LOG_CHANNEL")
	logStack := effectiveEnv(dotEnv, "LOG_STACK")

	active := csvContains(logChannel, "gelf") ||
		((logChannel == "" || csvContains(logChannel, "stack")) && csvContains(logStack, "gelf"))

	if !active {
		_ = os.Setenv("GELF_LOGGER_ENABLED", "false")
	}
}

// normalizePHPLogChannel bridges PHP-only LOG_CHANNEL values (like "stack", "single",
// or "gelf") so an unmodified Laravel PHP .env boots cleanly under go.laravel.com.
// If stripping "gelf" leaves valid Go channels (e.g. "stdout,gelf" -> "stdout"),
// those channels are preserved; otherwise it falls back to "stderr,daily".
func normalizePHPLogChannel(dotEnv map[string]string) {
	raw := effectiveEnv(dotEnv, "LOG_CHANNEL")
	if validGoLogChannels(raw) {
		return
	}

	if stripped := stripGelfChannel(raw); stripped != "" && validGoLogChannels(stripped) {
		_ = os.Setenv("LOG_CHANNEL", stripped)
		return
	}
	_ = os.Setenv("LOG_CHANNEL", "stderr,daily")
}

func effectiveEnv(dotEnv map[string]string, key string) string {
	if v, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(v)
	}
	return strings.TrimSpace(dotEnv[key])
}

func csvContains(raw, target string) bool {
	for part := range strings.SplitSeq(raw, ",") {
		if strings.EqualFold(strings.TrimSpace(part), target) {
			return true
		}
	}
	return false
}

func stripGelfChannel(raw string) string {
	var kept []string
	for part := range strings.SplitSeq(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" || strings.EqualFold(trimmed, "gelf") {
			continue
		}
		kept = append(kept, trimmed)
	}
	return strings.Join(kept, ",")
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
