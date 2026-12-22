package main

import (
	"os"
	"testing"
)

func unsetEnv(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatalf("failed to unset %s: %v", k, err)
		}
	}
}

func TestNormalizePHPGelfEnabled(t *testing.T) {
	tests := []struct {
		name    string
		procEnv map[string]string
		dotEnv  map[string]string
		wantOK  bool
		wantVal string
	}{
		{
			name:    "explicit true in proc env overridden when LOG_STACK lacks gelf",
			procEnv: map[string]string{"GELF_LOGGER_ENABLED": "true", "LOG_CHANNEL": "stack", "LOG_STACK": "daily"},
			wantOK:  true,
			wantVal: "false",
		},
		{
			name:    "explicit true in dotEnv overridden when LOG_STACK lacks gelf",
			dotEnv:  map[string]string{"GELF_LOGGER_ENABLED": "true", "LOG_CHANNEL": "stack", "LOG_STACK": "daily"},
			wantOK:  true,
			wantVal: "false",
		},
		{
			name:    "explicit true in proc env overridden when LOG_CHANNEL is stderr,daily",
			procEnv: map[string]string{"GELF_LOGGER_ENABLED": "true", "LOG_CHANNEL": "stderr,daily"},
			wantOK:  true,
			wantVal: "false",
		},
		{
			name:    "explicit false in proc env stays false when LOG_STACK includes gelf",
			procEnv: map[string]string{"GELF_LOGGER_ENABLED": "false", "LOG_CHANNEL": "stack", "LOG_STACK": "daily,gelf"},
			wantOK:  true,
			wantVal: "false",
		},
		{
			name:   "explicit false in dotEnv stays unset in proc env when LOG_STACK includes gelf",
			dotEnv: map[string]string{"GELF_LOGGER_ENABLED": "false", "LOG_CHANNEL": "stack", "LOG_STACK": "daily,gelf"},
			wantOK: false,
		},
		{
			name:   "unset GELF_LOGGER_ENABLED with LOG_CHANNEL=stack and LOG_STACK=daily,gelf in dotEnv stays unset",
			dotEnv: map[string]string{"LOG_CHANNEL": "stack", "LOG_STACK": "daily,gelf"},
			wantOK: false,
		},
		{
			name:   "unset GELF_LOGGER_ENABLED with LOG_CHANNEL=gelf in dotEnv stays unset",
			dotEnv: map[string]string{"LOG_CHANNEL": "gelf"},
			wantOK: false,
		},
		{
			name:    "unset GELF_LOGGER_ENABLED with LOG_CHANNEL=stdout, gelf in proc env stays unset",
			procEnv: map[string]string{"LOG_CHANNEL": "stdout, gelf"},
			wantOK:  false,
		},
		{
			name:    "unset GELF_LOGGER_ENABLED with empty LOG_CHANNEL and LOG_STACK=gelf stays unset",
			procEnv: map[string]string{"LOG_CHANNEL": "", "LOG_STACK": "gelf"},
			wantOK:  false,
		},
		{
			name:    "unset GELF_LOGGER_ENABLED with LOG_CHANNEL=stack and LOG_STACK=daily forces false",
			procEnv: map[string]string{"LOG_CHANNEL": "stack", "LOG_STACK": "daily"},
			wantOK:  true,
			wantVal: "false",
		},
		{
			name:    "unset GELF_LOGGER_ENABLED with LOG_CHANNEL=stack and empty LOG_STACK forces false",
			procEnv: map[string]string{"LOG_CHANNEL": "stack", "LOG_STACK": ""},
			wantOK:  true,
			wantVal: "false",
		},
		{
			name:    "unset GELF_LOGGER_ENABLED with LOG_CHANNEL=daily and LOG_STACK=daily,gelf forces false",
			procEnv: map[string]string{"LOG_CHANNEL": "daily", "LOG_STACK": "daily,gelf"},
			wantOK:  true,
			wantVal: "false",
		},
		{
			name:    "neither LOG_CHANNEL nor LOG_STACK set forces false",
			wantOK:  true,
			wantVal: "false",
		},
		{
			name:    "proc env LOG_STACK=daily overrides dotEnv LOG_STACK=daily,gelf",
			procEnv: map[string]string{"LOG_STACK": "daily"},
			dotEnv:  map[string]string{"LOG_CHANNEL": "stack", "LOG_STACK": "daily,gelf"},
			wantOK:  true,
			wantVal: "false",
		},
		{
			name:    "proc env empty LOG_STACK overrides dotEnv LOG_STACK=daily,gelf",
			procEnv: map[string]string{"LOG_STACK": ""},
			dotEnv:  map[string]string{"LOG_CHANNEL": "stack", "LOG_STACK": "daily,gelf"},
			wantOK:  true,
			wantVal: "false",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			unsetEnv(t, "GELF_LOGGER_ENABLED", "LOG_CHANNEL", "LOG_STACK")
			for k, v := range tc.procEnv {
				t.Setenv(k, v)
			}

			normalizePHPGelfEnabled(tc.dotEnv)

			got, ok := os.LookupEnv("GELF_LOGGER_ENABLED")
			if ok != tc.wantOK {
				t.Fatalf("GELF_LOGGER_ENABLED present = %v (val=%q), want %v", ok, got, tc.wantOK)
			}
			if tc.wantOK && got != tc.wantVal {
				t.Fatalf("GELF_LOGGER_ENABLED = %q, want %q", got, tc.wantVal)
			}
		})
	}
}

func TestNormalizePHPLogChannel(t *testing.T) {
	tests := []struct {
		name    string
		procEnv map[string]string
		dotEnv  map[string]string
		wantOK  bool
		wantVal string
	}{
		{
			name:    "proc env stdout,gelf preserves stdout",
			procEnv: map[string]string{"LOG_CHANNEL": "stdout,gelf"},
			wantOK:  true,
			wantVal: "stdout",
		},
		{
			name:    "dotEnv stdout,gelf preserves stdout",
			dotEnv:  map[string]string{"LOG_CHANNEL": "stdout,gelf"},
			wantOK:  true,
			wantVal: "stdout",
		},
		{
			name:    "stderr, daily, GELF preserves stderr,daily",
			procEnv: map[string]string{"LOG_CHANNEL": "stderr, daily, GELF"},
			wantOK:  true,
			wantVal: "stderr,daily",
		},
		{
			name:    "gelf alone falls back to stderr,daily",
			procEnv: map[string]string{"LOG_CHANNEL": "gelf"},
			wantOK:  true,
			wantVal: "stderr,daily",
		},
		{
			name:    "single,gelf falls back to stderr,daily",
			procEnv: map[string]string{"LOG_CHANNEL": "single,gelf"},
			wantOK:  true,
			wantVal: "stderr,daily",
		},
		{
			name:    "stack falls back to stderr,daily",
			procEnv: map[string]string{"LOG_CHANNEL": "stack"},
			wantOK:  true,
			wantVal: "stderr,daily",
		},
		{
			name:   "valid stderr,daily in dotEnv stays unset in proc env",
			dotEnv: map[string]string{"LOG_CHANNEL": "stderr,daily"},
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			unsetEnv(t, "GELF_LOGGER_ENABLED", "LOG_CHANNEL", "LOG_STACK")
			for k, v := range tc.procEnv {
				t.Setenv(k, v)
			}

			normalizePHPLogChannel(tc.dotEnv)

			got, ok := os.LookupEnv("LOG_CHANNEL")
			if ok != tc.wantOK {
				t.Fatalf("LOG_CHANNEL present = %v (val=%q), want %v", ok, got, tc.wantOK)
			}
			if tc.wantOK && got != tc.wantVal {
				t.Fatalf("LOG_CHANNEL = %q, want %q", got, tc.wantVal)
			}
		})
	}
}

func TestNormalizePHPGelfEnabledRunsBeforeLogChannel(t *testing.T) {
	tests := []struct {
		name           string
		dotEnv         map[string]string
		wantGelfOK     bool
		wantLogChannel string
	}{
		{
			name:           "LOG_CHANNEL=gelf keeps GELF enabled and normalizes LOG_CHANNEL",
			dotEnv:         map[string]string{"LOG_CHANNEL": "gelf"},
			wantGelfOK:     false,
			wantLogChannel: "stderr,daily",
		},
		{
			name:           "LOG_CHANNEL=stack with LOG_STACK=daily,gelf keeps GELF enabled and normalizes LOG_CHANNEL",
			dotEnv:         map[string]string{"LOG_CHANNEL": "stack", "LOG_STACK": "daily,gelf"},
			wantGelfOK:     false,
			wantLogChannel: "stderr,daily",
		},
		{
			name:           "LOG_CHANNEL=stdout,gelf keeps GELF enabled and preserves stdout",
			dotEnv:         map[string]string{"LOG_CHANNEL": "stdout,gelf"},
			wantGelfOK:     false,
			wantLogChannel: "stdout",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			unsetEnv(t, "GELF_LOGGER_ENABLED", "LOG_CHANNEL", "LOG_STACK")

			normalizePHPGelfEnabled(tc.dotEnv)
			normalizePHPLogChannel(tc.dotEnv)

			if got, ok := os.LookupEnv("GELF_LOGGER_ENABLED"); ok != tc.wantGelfOK {
				t.Fatalf("GELF_LOGGER_ENABLED present = %v (val=%q), want %v", ok, got, tc.wantGelfOK)
			}
			if got := os.Getenv("LOG_CHANNEL"); got != tc.wantLogChannel {
				t.Fatalf("LOG_CHANNEL = %q, want %q", got, tc.wantLogChannel)
			}
		})
	}
}
