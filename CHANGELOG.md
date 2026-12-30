# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.6.0] - 2026-12-30

### Added

- **Per-Destination Backup Storage & Disk Capacity (`/destinations`, `services/destinations`):** Added a **Storage** column on `/destinations` showing DB-tracked backup usage (`size_bytes` and active file count per disk from `files WHERE deleted_at IS NULL`) plus real filesystem capacity (`total`, `used`, and `available` space with a color-coded usage bar and manual refresh button) for **Local** (`syscall.Statfs`) and **SFTP** (`statvfs@openssh.com` with POSIX `df -Pk` SSH fallback) destinations via a 5-minute cached `GET /destinations/{destination}/capacity` endpoint.

## [2.5.3] - 2026-12-30

### Fixed

- **Rolling Supervisor Self-Update Restarts (`services/updater/updater.go`, `restart_unix.go`, `restart_other.go`):** Fixed `supervisorctl restart all` being killed mid-restart by `stopasgroup=true`/`killasgroup=true` (and closed pipes), leaving Supervisor programs stopped. Replaced it with a `Setsid`-detached rolling restart that restarts the web server first, waits until `http://127.0.0.1:${SERVER_PORT}/up` responds HTTP `200`, and then restarts the scheduler and workers sequentially (`scheduler` -> `mail` -> `backups`), while keeping `queuestatus.SignalRestart` gated strictly to `systemd`.

### Changed

- **Universal Standalone Restart & Process Manager Warning (`services/updater/updater.go`, `handlers/systemupdate/systemupdate.go`, `SystemUpdateCard.tsx`):** Added `syscall.Exec` in-place binary re-exec for non-Supervisor deployments (`systemd` and standalone CLI), added process manager detection (`supervisor`, `systemd`, `standalone`) with amber UI/dialog/toast warnings when standalone `queue:work` and `schedule:work` processes require a manual restart, and tightened frontend restart polling to reload only after `current_version === targetVersion`.

## [2.5.2] - 2026-12-29

### Changed

- **System Update Changelog Timeline (`services/updater/updater.go`, `SystemUpdateCard.tsx`):** Fetched up to 10 recent published GitHub Releases (`GET /repos/{owner}/{repo}/releases?per_page=10`, filtering out drafts/prereleases with `/releases/latest` fallback) and redesigned the collapsible panel into a Keep-a-Changelog timeline with version headers, `Latest`/`Installed` badges, formatted publish dates, semantic category pills, structured title/description items, subtle inline code styling, and shortened GitHub compare links.
- **Local Environment Update Check Visibility (`handlers/systemupdate/systemupdate.go`, `services/backupconfig/config.go`):** Allowed `GET /system/update` in `APP_ENV=local` so the update status and changelog timeline remain visible during local development while keeping `POST /system/update` disabled (`422`).

### Fixed

- **Release Notes Markdown Parser & Release Workflow (`SystemUpdateCard.tsx`, `.github/workflows/release-ecr.yml`):** Replaced the shared module-level `/g` regex in `renderInlineMarkdown` with a per-call `RegExp` and recursion guard to prevent infinite loops on nested formatting, and set `fetch-depth: 0` in the `release-binary` workflow job so automatic `Full Changelog` compare links generate reliably.

## [2.5.1] - 2026-12-29

### Fixed

- **Docker Overlayfs `EXDEV` Self-Update Swap (`services/updater/updater.go`):** Added `moveDir` (`copyDir` + `os.RemoveAll` fallback when `os.Rename` returns `EXDEV` / `invalid cross-device link` on Docker `overlayfs` lower-layer directories in `swapBuildDir`) and added an `EXDEV` `os.Remove` + `copyFile` fallback with `.bak` rollback when replacing the running executable, along with regression test `TestSwapBuildDirHandlesOverlayfsEXDEV`.

## [2.5.0] - 2026-12-29

### Added

- **Spatie-Style Audit Logs (`activity_log`, `/audit-logs`):** Added additive migration `2026_12_29_000007_create_activity_log_and_user_last_login` creating `activity_log` with string `subject_id`/`causer_id` (supporting int, ULID, and UUID identifiers), IP resolution (`Cf-Connecting-IP` / `r.IP()`), parsed `browser_detail`, automatic secret key redaction (`[REDACTED]`), and `impersonator_admin_id` attribution. Instrumented auth, users, data sources, schedules, destinations, backup logs, settings, menu items, queue/workflow actions, account settings, passkeys, and self-updates, with an admin **Audit Logs** DataTable page (`/audit-logs`), detail modal, sidebar menu seeder entry, and per-user deep-links from `/user`.
- **Per-User `last_login_at` & `last_active_at`:** Added nullable `last_login_at` (updated on email-code and passkey login events) and `last_active_at` (automatically updated by activity logs for the real acting user, ignoring admin impersonation) on `users`, displayed and sortable in `/user` and shown on `/user/{user}/edit`.

### Fixed

- **Release Notes Markdown & Clickable Links (`SystemUpdateCard.tsx`, `.github/workflows/release-ecr.yml`):** Rendered GitHub release notes with clickable links, bold, inline code, headings, and lists instead of raw plaintext, and populated GitHub Releases directly from `CHANGELOG.md`.
- **DataTable Multi-Select Combobox & Select Popovers:** Fixed multi-select `ComboboxFilter` URL parsing in `data-table-server-side.tsx` (preventing duplicate comma-joined query params such as `user=1,2,2`), widened/aligned multi-select `SelectFilter` popovers, and ensured the Audit Logs user ribbon clears properly when resetting filters.

## [2.4.0] - 2026-12-29

### Added

- **Single-Button Self Binary Update (`services/updater`, `/system/update`):** Added admin-only GitHub Releases update checking and in-place self-update from the **System Update** card on `/settings` (with clickable version link in the footer for admins). Downloads the matching `linux/amd64` or `linux/arm64` release tarball (static binary + `public/build` assets), verifies SHA-256 against `checksums.txt`, guards against archive path traversal/symlinks, runs a `list` smoke test and `migrate --force --seed`, atomically swaps the binary and frontend assets, and restarts Supervisor (`supervisorctl restart all`, or `SIGTERM` fallback). Automatically disabled in `APP_ENV=local` with a clear status notice.
- **GitHub Release Binary Workflow (`.github/workflows/release-ecr.yml`):** Added the `release-binary` job on `v*` tags to build and publish `mysql-dumper-go_<tag>_linux_{amd64,arm64}.tar.gz` bundles and `checksums.txt` to GitHub Releases alongside the multi-arch AWS ECR image.
- **Automatic Migrations on Container Startup (`docker/entrypoint.sh`):** Runs `/app/mysql-dumper-go migrate --force --seed` before starting Supervisor (opt-out with `AUTO_MIGRATE=false`).

## [2.3.0] - 2026-12-28

### Fixed

- **HTTPS Redirects & Trusted Proxy Defaults for Login:** Defaulted `TRUSTED_PROXIES` (when unset) to loopback and private/Docker proxy networks (`127.0.0.0/8`, `::1`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10`, `fc00::/7`, with `none`/`false` opt-out) in `bootstrap/env_bridge.go`, added global `upgradeHTTPSRedirects` middleware (`bootstrap/https_redirects.go`) to upgrade same-host `Location`, `X-Inertia-Location`, and `X-Inertia-Redirect` headers to `https://` behind TLS-terminating reverse proxies (preventing Mixed Content errors on `/login/verify-token` and `web.Back()`), aligned `passkeys.NewWebAuthn` with `r.IsSecure()`, updated `.env.example` / `README.md`, and added unit & feature tests (`bootstrap/env_bridge_test.go`, `tests/feature/passwordless_auth_test.go`).

### Changed

- **Framework Upgrade (`go.laravel.com` `v0.4.0` → `v0.7.0`):** Upgraded `go.laravel.com` to `v0.7.0`, migrated `Middleware.Proxies` to `Middleware.TrustedProxies` in `bootstrap/app.go`, and verified the full Go test suite and TypeScript checks.

## [2.2.0] - 2026-12-22

### Added

- **GELF / Graylog Logging (`laravel-go-gelf-logger`):** Integrated `github.com/shadowbane/laravel-go-gelf-logger` in `bootstrap/app.go`, documented all 10 `GELF_LOGGER_*` environment variables in `.env.example`, and added the `gelf:send-test-exception` connectivity command. Added `normalizePHPGelfEnabled` in `main.go` to enforce Laravel PHP's `LOG_CHANNEL` / `LOG_STACK` opt-in gate (forcing `GELF_LOGGER_ENABLED=false` unless `gelf` is active in `LOG_CHANNEL` or `LOG_STACK`, while preserving remaining valid Go channels such as `stdout,gelf` → `stdout`), along with unit tests (`main_test.go`) and TCP feature tests (`tests/feature/gelf_logger_test.go`).
- **Persistent DataTable Filters (`resources/js/components/ui/data-table-server-side.tsx`):** Added per-user, per-route `localStorage` persistence (`datatable:filters:v1:<userId>:<path>`) for search, filter, and sort state across all server-side DataTable pages (`/settings`, `/data-sources`, `/backup-logs`, `/schedules`, `/queue`, `/user`, `/destinations`, `/role`, `/menu-item`), automatically restoring the last active filters when returning from edit/Back/Cancel or same-page action redirects and clearing stored state on **Reset All** or manual filter removal.

## [2.1.0] - 2026-12-20

### Added

- **Horizon-Inspired Queue & Worker Monitor (`/queue`):** Per-queue workload cards (`mail` and `backups`), 60-minute hourly throughput sparkline, worker process registry with per-PID queue badges and `active`/`stale`/`paused` health indicators, recent jobs list, recent workflow runs inspector with inline Retry/Cancel controls, and per-job-type performance metrics (`Avg`/`Max` runtime).
- **Dedicated `mail` & `backups` Queues:** Routed `SendLoginTokenEmail` to `mail` and `RunBackup` workflows to `backups` so long-running dumps never block login emails; split `docker/app.conf` into isolated `mysql-dumper-worker-mail` and `mysql-dumper-worker-backups` Supervisor workers, added `.air.queue.toml` for local multi-queue development, and added per-queue pause/resume/ping/clear actions (`?queue=mail|backups`).
- **Automatic 5-Minute Idle Worker Heartbeats:** Scheduled `queue:heartbeat` every 5 minutes (`commands/schedule.go`) with per-queue `UniqueFor: 5m` deduplication to probe idle, unpaused queues automatically.

### Changed

- **View-Only Roles (`/role`):** Disabled role create, edit, and delete routes, handlers, and UI actions while keeping read-only listing (`name`, `slug`, `description`, `users_count`).

## [2.0.1] - 2026-12-20

### Changed

- **Immutable Email Addresses:** Disabled email address changes on both Account Profile settings (`/account-settings/profile`) and Admin User Edit (`/user/{user}/edit`), enforced in both the UI and backend validation.

### Removed

- **Two-Factor Authentication (TOTP):** Removed 2FA routes, handlers, model fields, UI pages/components, and dependencies (`github.com/pquerna/otp`, `github.com/skip2/go-qrcode`) in favor of passwordless email codes and passkeys.

## [2.0.0] - 2026-12-20

### Added

- **Dynamic Settings & Post-Quantum Secret Vault (`services/secrets`, `services/settings`):** Database-backed runtime settings (`/settings`) with ML-KEM-1024 + HKDF-SHA3-512 + AES-256-GCM encryption backed by a mounted local keypair (`SECRETS_KEY_PATH`, `secrets:keygen`).
- **Database-Managed Backup Destinations (`/destinations`):** Configure multiple S3-compatible, SSH-key-only SFTP, and Local destinations dynamically with encrypted credentials, active toggles, and live connection testing.
- **Passwordless Authentication & Passkeys:** 8-character alphanumeric single-use email login tokens sent asynchronously over the queue (with dynamic SMTP settings + `.env` fallback and resend rate limiting), Cloudflare Turnstile protection, and WebAuthn Passkeys (`/account-settings/passkeys`) that bypass email codes and Turnstile.
- **Admin Queue & Worker Monitor (`/queue`):** Real-time 5-second auto-refresh dashboard showing worker heartbeats, queue depth, active/failed jobs, workflow recovery, pause/resume, and remote worker restart (`laravel:queue-restart`).
- **Single-Container Docker & CI/CD Pipeline:** Multi-stage `Dockerfile` running web, queue worker, and scheduler under Supervisor, GitHub Actions workflow (`.github/workflows/release-ecr.yml`) building multi-arch (`linux/amd64`, `linux/arm64`) images tagged with both version and `latest` on AWS ECR, and build-time version injection displayed in the application footer (`dev` locally).
- **Updated Branding & Server-Side DataTable:** Custom DB Dumper logo/favicons, icon-only top navigation header, and upgraded server-side `DataTable` across Data Sources, Schedules, Destinations, Settings, Backup Logs, and Failed Jobs.

### Changed

- **S3-Only Backup Downloads:** Restricted archive downloads strictly to S3-compatible destinations (`403 Forbidden` for Local/SFTP files and disabled download buttons in the UI).

### Removed

- **PHP Session Bridge (`third_party/laravel-go-phpsession`):** Removed PHP session interoperability in favor of native Go Redis sessions (`SESSION_DRIVER=redis`).

## [1.0.0] - 2026-12-20

### Added

- **Laravel for Go Application Rewrite:** Full rewrite of `mysql-dumper` on `go.laravel.com v0.4.0` with 100% schema and `.env` compatibility with the PHP counterpart (`bootstrap/env_bridge.go`, isolated `go_*` runtime tables, `$2y$` bcrypt, and Laravel Classic AES-256-CBC encrypted attributes).
- **Pure-Go Streaming MySQL Dumper (`services/dumper`):** Consistent `REPEATABLE READ` InnoDB snapshots, type-aware SQL literal formatting, compact `mysqldump`-style extended `INSERT` statements, views/routines/events/triggers dumping, streaming `github.com/klauspost/compress/gzip` compression, and `.zip` archive assembly (`zip.Store` for pre-compressed `.gz` streams, `zip.Deflate` for `backup_metadata.json` and `extractor.sh`).
- **Durable Multi-Stage Backup Workflow (`workflows/run_backup.go`):** 4-stage `go.laravel.com/workflow` pipeline (`dump` → `prepare-destinations` → concurrent `store:<destID>` fan-out with per-destination exponential backoff → deterministic `finalize` with `Completed` / `Partially Failed` / `Failed` resolution and temporary file cleanup).
- **Multi-Destination Storage Drivers (`services/destinations`):**
  - Local disk storage with upload size verification and MD5 hashing.
  - S3-compatible storage with automatic single-PUT / 8 MiB multipart uploads, presigned download redirects, size-mismatch rollback, and DB-error cleanup.
  - SFTP storage with public-key and password authentication, remote stat verification, streaming downloads, explicit private-key error reporting, and rollback cleanup.
- **Retention & Reconciliation Commands (`commands/`):** `backups:dispatch-scheduled`, `backups:cleanup` (GFS retention preserving newest and locked backups), and `backups:reconcile`, scheduled alongside `workflow:recover` and `workflow:prune`.
- **Shared PHP/Go Sessions:** Integrated `github.com/shadowbane/laravel-go-phpsession` for bidirectional Redis session sharing with the PHP application.
- **RILT React/Inertia Frontend (`resources/js/`):**
  - Sidebar/header shell, ShadCN UI components, `en`/`id` i18n, user impersonation, and TOTP two-factor authentication.
  - Auto-refreshing Dashboard (`usePoll` every 10s).
  - PHP-parity Backup Logs index (`DataTable` with 8 columns, 5 filters, clickable rows) and detail page (overview, timeline with metadata toggle, files list, backup-ID-verified lock/unlock dialog, retry action).
  - Administration CRUD for Data Sources, Schedules, Users, Roles, and dynamic drag-and-drop Menu Items (`dnd-kit-sortable-tree`).
  - Persistent root `<Toaster />` in `resources/js/app.tsx` to prevent toast replay on Inertia navigation.
- **Development & Proxy Support:** Air hot-reload scripts (`npm run dev`, `dev:server`, `dev:air`, `dev:queue`, `dev:vite`), Herd TLS auto-detection in `vite.config.ts`, and `TRUSTED_PROXIES` middleware support for HTTPS reverse proxies.
- **Automated Test Suite:** 29 unit, workflow, S3/SFTP integration, auth/validation, HTTPS proxy, and feature tests.

[unreleased]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.6.0...HEAD
[2.6.0]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.5.3...v2.6.0
[2.5.3]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.5.2...v2.5.3
[2.5.2]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.5.1...v2.5.2
[2.5.1]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.5.0...v2.5.1
[2.5.0]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.4.0...v2.5.0
[2.4.0]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.3.0...v2.4.0
[2.3.0]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.2.0...v2.3.0
[2.2.0]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.1.0...v2.2.0
[2.1.0]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.0.1...v2.1.0
[2.0.1]: https://github.com/shadowbane/mysql-dumper-go/compare/v2.0.0...v2.0.1
[2.0.0]: https://github.com/shadowbane/mysql-dumper-go/compare/v1.0.0...v2.0.0
[1.0.0]: https://github.com/shadowbane/mysql-dumper-go/releases/tag/v1.0.0
