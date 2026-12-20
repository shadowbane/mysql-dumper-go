# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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

[unreleased]: https://github.com/yayasanvitka/mysql-dumper-go/compare/v1.0.0...HEAD
[1.0.0]: https://github.com/yayasanvitka/mysql-dumper-go/releases/tag/v1.0.0
