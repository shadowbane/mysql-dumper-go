# Add GELF Logger (`laravel-go-gelf-logger`)

## Goal

Integrate `github.com/shadowbane/laravel-go-gelf-logger` into `mysql-dumper-go` so structured `slog` records and exceptions are shipped to Graylog / GELF 1.1 using the same `.env` variables and payload schema as the PHP counterpart (`shadowbane/laravel-gelf-logger`). Match PHP's channel/stack gating so GELF delivery is stopped whenever `gelf` is not active via `LOG_CHANNEL` / `LOG_STACK` (even if `GELF_LOGGER_ENABLED=true` is present in a copied PHP `.env`), while still allowing `GELF_LOGGER_ENABLED=false` to explicitly disable it when active, keeping tests isolated and local `.env.example` safe by default.

## Assumptions

1. **All configuration comes from `.env`** — Register `gelf.New()` with no hardcoded functional options (`gelf.With*`) so production deployments can configure `GELF_LOGGER_*` purely via environment variables (and reuse existing PHP `.env` files unchanged).
2. **Authoritative PHP-compatible channel/stack gate in `main.go`** — Because `laravel-go-gelf-logger` defaults `GELF_LOGGER_ENABLED=true` when unset and ignores `LOG_CHANNEL` / `LOG_STACK`, `main.go` runs `normalizePHPGelfEnabled(envVars)` **before** `normalizePHPLogChannel(envVars)`:
   - `gelf` is active iff `LOG_CHANNEL` (comma-separated, case-insensitive) contains `gelf`, OR `LOG_CHANNEL` is empty (PHP's default `stack`) or contains `stack` AND `LOG_STACK` (comma-separated, case-insensitive) contains `gelf`.
   - If `gelf` is **not** active, force `os.Setenv("GELF_LOGGER_ENABLED", "false")` **regardless** of whether `GELF_LOGGER_ENABLED` was set to `true` in process env or `.env` (so a copied PHP `.env` with `GELF_LOGGER_ENABLED=true` and `LOG_STACK=daily` still stops delivery).
   - If `gelf` **is** active, touch nothing: an explicit `GELF_LOGGER_ENABLED=false` (in process env or `.env`) still disables it, and unset/empty falls through to the package default of `true`.
   - Process environment variables take precedence over `.env` via `os.LookupEnv` (so e.g. `LOG_STACK=` or `LOG_STACK=daily` in the environment overrides `.env`'s `LOG_STACK=daily,gelf`).
   - `normalizePHPLogChannel(envVars)` strips `gelf` from `LOG_CHANNEL` and preserves any remaining valid Go channels (e.g. `stdout,gelf` → `stdout`), falling back to `stderr,daily` only when nothing remains or non-Go channels remain (e.g. `gelf`, `stack`, `single,gelf`).
3. **Safe local development default in `.env.example`** — `.env.example` keeps `GELF_LOGGER_ENABLED=false` (matching `TURNSTILE_ENABLED=false`) and documents that `gelf` must be in `LOG_CHANNEL` or `LOG_STACK` (when `LOG_CHANNEL=stack`) for GELF delivery to run, and `GELF_LOGGER_ENABLED=false` can still explicitly disable it.
4. **No project-specific custom tags or processors hardcoded in Go** — Tags (such as an app identifier) are supplied via `GELF_LOGGER_TAGS` in `.env`, alongside the automatic `glfapp` tag.
5. **Disabled by default in tests** — `tests/tests.go` sets `GELF_LOGGER_ENABLED=false` so existing feature tests do not open sockets or register the `gelf:flush` tick, while GELF-specific tests override it via `laraveltest.Env(...)`.

## Steps

### 1. [DONE] Add `github.com/shadowbane/laravel-go-gelf-logger` to `go.mod` / `go.sum`

Install the package and tidy module files:

```bash
go get github.com/shadowbane/laravel-go-gelf-logger
go mod tidy
```

- **Files changed:** `go.mod`, `go.sum`
- **Verify:**
  ```bash
  grep 'github.com/shadowbane/laravel-go-gelf-logger' go.mod
  ```
  **Expected:** Prints a direct `require` entry for `github.com/shadowbane/laravel-go-gelf-logger` (e.g. `v0.1.0` or newer) with no errors.

---

### 2. [DONE] Register the GELF package in `bootstrap/app.go`

Edit `bootstrap/app.go`:

1. Add the import in the external packages import block:
   ```go
   gelf "github.com/shadowbane/laravel-go-gelf-logger"
   ```
2. Inside `Options() laravel.Options`, add the `Packages` field right after `Configure: ApplyPHPEnvBridge,`:
   ```go
   		Configure: ApplyPHPEnvBridge,
   		Packages: []laravel.Package{
   			gelf.New(),
   		},
   ```

- **Files changed:** `bootstrap/app.go`
- **Verify:**
  ```bash
  go vet ./bootstrap/... && GELF_LOGGER_ENABLED=false go run . list | grep 'gelf:send-test-exception'
  ```
  **Expected:** `go vet` exits 0, and `list` output includes the `gelf:send-test-exception` command.

---

### 3. [DONE] Document `GELF_LOGGER_*` variables in `.env.example`

Added the `GELF_LOGGER_*` block directly after `LOG_LEVEL=debug` in `.env.example` (comment updated in Step 9 to reflect `LOG_STACK` opt-in).

- **Files changed:** `.env.example`
- **Verify:**
  ```bash
  grep -c '^GELF_LOGGER_' .env.example
  ```
  **Expected:** Outputs `10`.

---

### 4. [DONE] Disable GELF by default in `tests/tests.go`

Added `"GELF_LOGGER_ENABLED": "false",` to the default `laraveltest.Env(map[string]string{...})` map in `tests/tests.go`.

- **Files changed:** `tests/tests.go`
- **Verify:**
  ```bash
  go test ./tests/feature -run TestWelcome
  ```
  **Expected:** Passes (`ok  	app/tests/feature`).

---

### 5. [DONE] Add GELF integration feature tests in `tests/feature/gelf_logger_test.go`

Created `tests/feature/gelf_logger_test.go` with `TestGELFLoggerDisabledByDefaultInTests` and `TestGELFLoggerSendsTestExceptionOverTCP` (hardened in Step 10).

- **Files changed:** `tests/feature/gelf_logger_test.go`
- **Verify:**
  ```bash
  go test -v ./tests/feature -run TestGELFLogger
  ```
  **Expected:** Both `TestGELFLoggerDisabledByDefaultInTests` and `TestGELFLoggerSendsTestExceptionOverTCP` pass (`PASS`).

---

### 6. [DONE] Document `gelf:send-test-exception` in `README.md`

Added `go run . gelf:send-test-exception` to the `## CLI Commands` table in `README.md`.

- **Files changed:** `README.md`
- **Verify:**
  ```bash
  grep 'gelf:send-test-exception' README.md
  ```
  **Expected:** Prints the `gelf:send-test-exception` table row.

---

### 7. [DONE] Gate GELF delivery on `LOG_CHANNEL` / `LOG_STACK` and preserve Go channels in `main.go`

Edit `main.go`:

1. Call `normalizePHPGelfEnabled(envVars)` **before** `normalizePHPLogChannel(envVars)` inside `main()`:
   ```go
   func main() {
   	envVars := readDotEnv(".env")
   	normalizePHPGelfEnabled(envVars)
   	normalizePHPLogChannel(envVars)
   	normalizePHPMailMailer(envVars)
   	laravel.Run(bootstrap.Options())
   }
   ```
2. Add `normalizePHPGelfEnabled`, `effectiveEnv`, `csvContains`, and `stripGelfChannel`, and update `normalizePHPLogChannel` to preserve remaining valid Go channels when stripping `gelf` (e.g. `stdout,gelf` → `stdout`):
   ```go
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
   ```

- **Files changed:** `main.go`
- **Verify:**
  ```bash
  go vet . \
    && LOG_CHANNEL=stack LOG_STACK=daily GELF_LOGGER_ENABLED=true go run . gelf:send-test-exception 2>&1 | grep -i 'disabled' \
    && out=$(LOG_CHANNEL=stack LOG_STACK=daily,gelf GELF_LOGGER_ENABLED= GELF_LOGGER_TRANSPORT=udp GELF_LOGGER_HOST=127.0.0.1 GELF_LOGGER_PORT=12201 go run . gelf:send-test-exception 2>&1) \
    && echo "$out" \
    && ! echo "$out" | grep -qi 'disabled'
  ```
  **Expected:** `go vet .` exits 0; the disabled-path run (`LOG_CHANNEL=stack LOG_STACK=daily GELF_LOGGER_ENABLED=true`) prints a `"disabled"` warning even though `GELF_LOGGER_ENABLED=true` was set; the positive-path run (`LOG_CHANNEL=stack LOG_STACK=daily,gelf`) prints `"Test exception sent to GELF logger successfully."` with no `"disabled"` warning.

---

### 8. [DONE] Add unit tests for `normalizePHPGelfEnabled` and `normalizePHPLogChannel` in `main_test.go`

Create `main_test.go` in `package main`:

1. Add a helper `unsetEnv(t *testing.T, keys ...string)` that registers restoration via `t.Setenv(k, "")` and then calls `_ = os.Unsetenv(k)` for each key so subtests are isolated from the host environment and `os.LookupEnv` sees keys as truly unset.
2. Add `TestNormalizePHPGelfEnabled` as a table-driven test asserting both presence (`ok`) and value of `os.LookupEnv("GELF_LOGGER_ENABLED")`, covering:
   - `GELF_LOGGER_ENABLED=true` (process env) + `LOG_CHANNEL=stack` + `LOG_STACK=daily` → `"false"` (gate overrides explicit `true`).
   - `GELF_LOGGER_ENABLED=true` (`.env`) + `LOG_CHANNEL=stack` + `LOG_STACK=daily` → `"false"`.
   - `GELF_LOGGER_ENABLED=true` (process env) + `LOG_CHANNEL=stderr,daily` (no `gelf`, no `stack`) → `"false"`.
   - `GELF_LOGGER_ENABLED=false` (process env) + `LOG_CHANNEL=stack` + `LOG_STACK=daily,gelf` → stays `"false"` (untouched).
   - `GELF_LOGGER_ENABLED=false` (`.env`, unset in process env) + `LOG_CHANNEL=stack` + `LOG_STACK=daily,gelf` → stays unset in process env (`ok == false`), so `.env`'s explicit `"false"` is preserved.
   - Unset `GELF_LOGGER_ENABLED` + `LOG_CHANNEL=stack` + `LOG_STACK=daily,gelf` (in `.env`) → stays unset (`ok == false`, package default `true`).
   - Unset `GELF_LOGGER_ENABLED` + `LOG_CHANNEL=gelf` (in `.env`) → stays unset (`ok == false`).
   - Unset `GELF_LOGGER_ENABLED` + `LOG_CHANNEL=stdout, gelf` (in process env) → stays unset (`ok == false`).
   - Unset `GELF_LOGGER_ENABLED` + `LOG_CHANNEL=""` (unset, PHP default `stack`) + `LOG_STACK=gelf` → stays unset (`ok == false`).
   - Unset `GELF_LOGGER_ENABLED` + `LOG_CHANNEL=stack` + `LOG_STACK=daily` → `"false"`.
   - Unset `GELF_LOGGER_ENABLED` + `LOG_CHANNEL=stack` + `LOG_STACK=""` → `"false"`.
   - Unset `GELF_LOGGER_ENABLED` + `LOG_CHANNEL=daily` + `LOG_STACK=daily,gelf` → `"false"`.
   - Unset `GELF_LOGGER_ENABLED` + neither `LOG_CHANNEL` nor `LOG_STACK` set → `"false"`.
   - Process env override: `.env` has `LOG_CHANNEL=stack` and `LOG_STACK=daily,gelf`, process env has `LOG_STACK=daily` (and a second case with `LOG_STACK=""`) → `"false"`.
3. Add `TestNormalizePHPLogChannel` covering:
   - `LOG_CHANNEL=stdout,gelf` (process env and `.env`) → `"stdout"` (preserves valid Go channel).
   - `LOG_CHANNEL=stderr, daily, GELF` → `"stderr,daily"`.
   - `LOG_CHANNEL=gelf` → `"stderr,daily"`.
   - `LOG_CHANNEL=single,gelf` → `"stderr,daily"`.
   - `LOG_CHANNEL=stack` → `"stderr,daily"`.
   - `LOG_CHANNEL=stderr,daily` (in `.env`) → stays unset in process env (already valid).
4. Add `TestNormalizePHPGelfEnabledRunsBeforeLogChannel` that runs `normalizePHPGelfEnabled(dotEnv)` followed by `normalizePHPLogChannel(dotEnv)` for:
   - `{"LOG_CHANNEL": "gelf"}` → `GELF_LOGGER_ENABLED` stays unset (`ok == false`) AND `LOG_CHANNEL == "stderr,daily"`.
   - `{"LOG_CHANNEL": "stack", "LOG_STACK": "daily,gelf"}` → `GELF_LOGGER_ENABLED` stays unset (`ok == false`) AND `LOG_CHANNEL == "stderr,daily"`.
   - `{"LOG_CHANNEL": "stdout,gelf"}` → `GELF_LOGGER_ENABLED` stays unset (`ok == false`) AND `LOG_CHANNEL == "stdout"`.

- **Files changed:** `main_test.go` (new)
- **Verify:**
  ```bash
  go test -v . -run 'TestNormalizePHP'
  ```
  **Expected:** All subtests of `TestNormalizePHPGelfEnabled`, `TestNormalizePHPLogChannel`, and `TestNormalizePHPGelfEnabledRunsBeforeLogChannel` pass (`PASS`).

---

### 9. [DONE] Update `.env.example` GELF comment

Edit `.env.example` line 17 to accurately describe the authoritative channel/stack gate:

Replace:
```env
# GELF / Graylog logger (defaults to enabled when omitted so copied PHP .env files work automatically)
```
with:
```env
# GELF / Graylog logger (requires gelf in LOG_CHANNEL or in LOG_STACK when LOG_CHANNEL=stack; set GELF_LOGGER_ENABLED=false to explicitly disable)
```

- **Files changed:** `.env.example`
- **Verify:**
  ```bash
  grep 'LOG_STACK' .env.example
  ```
  **Expected:** Prints the updated comment line referencing `LOG_CHANNEL`, `LOG_STACK`, and `GELF_LOGGER_ENABLED=false`.

---

### 10. [DONE] Harden `tests/feature/gelf_logger_test.go` and run full verification

Edit `tests/feature/gelf_logger_test.go` inside `TestGELFLoggerSendsTestExceptionOverTCP`:

1. Add `"errors"` and `"io"` imports.
2. Keep `net.Listen("tcp", "127.0.0.1:0")` and `net.SplitHostPort` before `tests.New(t, ...)`, but **move** `tcpLn.SetDeadline(time.Now().Add(5 * time.Second))` and launching the accept goroutine to **after** `tests.New(t, ...)` and the `gelf.From` check (right before `client.Command("gelf:send-test-exception")`), so slow DB migration during boot cannot consume the accept deadline.
3. Change the accept goroutine to loop over connections and null-delimited (`'\x00'`) JSON frames until it finds a payload where `payload["_exception_class"] == "*gelf.TestError"` (ignoring any incidental earlier log frames and clean `io.EOF` between connections), and send that parsed `map[string]any` to `received := make(chan map[string]any, 1)`:
   ```go
   	if tcpLn, ok := ln.(*net.TCPListener); ok {
   		if err := tcpLn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
   			t.Fatalf("failed to set listener deadline: %v", err)
   		}
   	}

   	received := make(chan map[string]any, 1)
   	errCh := make(chan error, 1)
   	go func() {
   		for {
   			conn, err := ln.Accept()
   			if err != nil {
   				errCh <- err
   				return
   			}
   			found, err := func() (bool, error) {
   				defer conn.Close()
   				if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
   					return false, err
   				}
   				reader := bufio.NewReader(conn)
   				for {
   					frame, err := reader.ReadBytes('\x00')
   					if err != nil {
   						if errors.Is(err, io.EOF) {
   							return false, nil
   						}
   						return false, err
   					}
   					raw := bytes.TrimSuffix(frame, []byte{0})
   					var p map[string]any
   					if err := json.Unmarshal(raw, &p); err != nil {
   						return false, err
   					}
   					if p["_exception_class"] == "*gelf.TestError" {
   						received <- p
   						return true, nil
   					}
   				}
   			}()
   			if found {
   				return
   			}
   			if err != nil {
   				errCh <- err
   				return
   			}
   		}
   	}()
   ```
4. Receive `var payload map[string]any` directly from `received` and keep the existing assertions on `version`, `_service`, `_exception_class`, and `_tags`.

Then format and run the full Go verification suite:

- **Files changed:** `tests/feature/gelf_logger_test.go`
- **Verify:**
  ```bash
  gofmt -w . && go vet ./... && go test ./... && go build ./...
  ```
  **Expected:** Zero formatting diffs, `go vet ./...` exits 0, all packages (including root `app` and `app/tests/feature`) pass `go test ./...`, and `go build ./...` succeeds cleanly.
