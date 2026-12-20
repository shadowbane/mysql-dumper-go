# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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

[unreleased]: https://github.com/yayasanvitka/mysql-dumper-go/compare/v2.0.1...HEAD
[2.0.1]: https://github.com/yayasanvitka/mysql-dumper-go/compare/v2.0.0...v2.0.1
[2.0.0]: https://github.com/yayasanvitka/mysql-dumper-go/compare/v1.0.0...v2.0.0
[1.0.0]: https://github.com/yayasanvitka/mysql-dumper-go/releases/tag/v1.0.0
