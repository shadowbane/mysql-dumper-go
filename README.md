# MySQL Dumper (Laravel for Go)

A MySQL database backup manager built with **Laravel for Go** (`go.laravel.com`), **React 19 + Inertia v3 + ShadCN UI** (based on `yayasanvitka/initial-project-rilt`), a pure-Go streaming MySQL dumper, durable multi-stage backup workflows, ML-KEM-1024 encrypted dynamic settings/destinations, and passwordless email/passkey login.

---

## Features

- **Pure-Go MySQL Dumper (`services/dumper`):** Consistent `REPEATABLE READ` InnoDB snapshots, type-aware SQL literal escaping, compact extended `INSERT`s, views/routines/events/triggers, streaming `klauspost/compress/gzip`, and `.zip` packaging (`zip.Store` for pre-compressed `.gz` streams + `backup_metadata.json` & `extractor.sh`).
- **Durable Multi-Stage Workflows (`workflows/run_backup.go`):** Built on `go.laravel.com/workflow`. Each backup survives worker restarts, fans out uploads concurrently across destinations, retries only failing destinations with exponential backoff, and deterministically resolves `Completed`, `Partially Failed`, or `Failed`.
- **Multi-Destination Storage (`services/destinations`):** Local filesystem, S3-compatible object storage (auto single-PUT / 8 MiB multipart + presigned downloads), and SFTP (key & password auth), with upload size verification, MD5 hashing, and automatic rollback on failure.
- **GFS Retention & Lock Protection (`services/cleanup`):** Scheduled cleanup preserving newest and locked backups, with backup-ID-verified Lock/Unlock confirmation.
- **Full Admin & RILT UI:** Auto-refreshing dashboard, backup logs & detail timeline, data sources, schedules, dynamic settings & backup destinations, Horizon-inspired queue monitor (separate `mail` & `backups` queues, throughput/metrics, idle heartbeats, workflow retry/cancel), users, view-only roles, drag-and-drop dynamic sidebar menu builder, user impersonation, passwordless email/passkey login, `en`/`id` i18n, and persistent per-user `localStorage` filters across all server-side DataTables.
- **GELF / Graylog Logging (`laravel-go-gelf-logger`):** Non-blocking buffered GELF 1.1 structured log & exception delivery over UDP/TCP, gated on `gelf` being active in `LOG_CHANNEL` or `LOG_STACK` (matching Laravel PHP behavior).

---

## Backup Workflow Flowchart

```mermaid
flowchart TD
    Trigger["Trigger Backup (Manual UI / API / backups:dispatch-scheduled)"]
    CreateLog["Create BackupLog (status: Pending) + Initial Timeline"]
    StartWF["workflow.StartOnce('backup:<id>', RunBackup)"]

    Trigger --> CreateLog --> StartWF --> Stage1

    subgraph S1["Stage 1: Dump Database (tries=1, timeout=1h)"]
        Stage1["Set status: Running + workflow_run_id"]
        Snap["REPEATABLE READ Consistent Snapshot"]
        Dump["Stream tables, views, routines, triggers -> klauspost/gzip (.sql.gz)"]
        Zip["Package .zip (zip.Store for .gz + metadata + extractor.sh)"]
        Ready["Set status: Backup Ready + file_size + Timeline"]
        Stage1 --> Snap --> Dump --> Zip --> Ready
    end

    DumpErr["mark-dump-failed -> status: Failed + error log"]
    S1 -- "Dump error (Fatal)" --> DumpErr

    subgraph S2["Stage 2: Prepare Destinations (tries=1)"]
        Prep["Load BACKUP_DESTINATIONS (local / s3 / sftp)"]
        SeedTL["Seed per-destination 'Storing to Destinations' timelines"]
        Prep --> SeedTL
    end

    PrepErr["Cleanup temp .zip + mark-prepare-failed -> status: Failed"]
    Ready --> Prep
    Prep -- "No destinations configured" --> PrepErr

    subgraph S3["Stage 3: Concurrent Fan-Out Delivery (run.Go)"]
        Policy["Load delivery-policy (MaxAttempts & exponential backoff)"]
        Local["store:local_local (upload + size verify + MD5 + files row)"]
        S3Dest["store:s3_* (WriteStream + HEAD size verify + MD5 + files row)"]
        SFTP["store:sftp_* (SSH/SFTP upload + Stat verify + MD5 + files row)"]
        Retry{"Attempt < MaxAttempts?"}
        Backoff["Suspend step & retry ONLY failed destination (exponential backoff)"]

        Policy --> Local
        Policy --> S3Dest
        Policy --> SFTP
        Local -- "Error" --> Retry
        S3Dest -- "Error" --> Retry
        SFTP -- "Error" --> Retry
        Retry -- "Yes" --> Backoff --> Policy
    end

    SeedTL --> Policy

    FanIn["Fan-In: Wait for ALL destinations (never short-circuit)"]
    Local -- "Success" --> FanIn
    S3Dest -- "Success" --> FanIn
    SFTP -- "Success" --> FanIn
    Retry -- "No (exhausted)" --> FanIn

    subgraph S4["Stage 4: Deterministic Finalize (tries=3)"]
        Eval{"Evaluate outcomes"}
        Comp["All succeeded -> status: Completed"]
        Partial["Some succeeded, some failed -> status: Partially Failed + warning"]
        Fail["All failed -> status: Failed + error"]
        Cleanup["Always remove temp .zip & empty temp dirs"]

        Eval -- "failures == 0" --> Comp --> Cleanup
        Eval -- "successes > 0 & failures > 0" --> Partial --> Cleanup
        Eval -- "successes == 0" --> Fail --> Cleanup
    end

    FanIn --> Eval

    Recover["Recovery & Maintenance: workflow:recover (5m), backups:reconcile (15m), backups:cleanup (02:00)"]
    Cleanup -.-> Recover
```

---

## Requirements

- **Go** `1.25+` (tested with `go1.27.1`)
- **Node.js** `22.18+` / `24.11+`
- **MySQL** `8.0+` (can share the existing PHP `mysql-dumper` database)
- **Redis** (for shared PHP/Go sessions and queue)

---

## Installation & Setup

### 1. Configure `.env`

Copy `.env.example` (or copy your existing PHP `mysql-dumper/.env` directly):

```bash
cp .env.example .env
```

Standard PHP `DB_*`, `REDIS_*`, `SESSION_*`, `AWS_*`, and `SFTP_*` variables are bridged automatically by `bootstrap/env_bridge.go`.

Key environment variables:

```env
APP_URL=https://mysql-dumper-go.test
SERVER_HOST=127.0.0.1
SERVER_PORT=28980
# Loopback + private/Docker proxy networks are trusted by default when unset; set * to trust any calling proxy
# TRUSTED_PROXIES=*

# Sessions (redis, database, or cookie)
SESSION_DRIVER=redis
REDIS_PREFIX=mysql_dumper_ec_

# Destinations (accepts PHP class names or short names: local, s3, sftp)
BACKUP_DESTINATIONS='[{"class":"App\\Services\\Destinations\\LocalBackupDestination","disk":"local","path":"database-backups"},{"class":"App\\Services\\Destinations\\SftpBackupDestination","disk":"sftp","path":"database-backups"}]'

# Compression & Retry policy
DB_DUMP_COMPRESSION_METHOD=gzip
DB_DUMP_COMPRESSION_LEVEL=9
BACKUP_DELIVERY_MAX_ATTEMPTS=5
BACKUP_DELIVERY_RETRY_BASE_SECONDS=60
BACKUP_DELIVERY_RETRY_MAX_SECONDS=3600
BACKUP_STUCK_AFTER_MINUTES=120
```

> **SFTP Private Key:** Relative `SFTP_PRIVATE_KEY` paths (e.g. `app/private/test-key`) resolve under `storage/` first (matching PHP's `storage_path()`). Ensure the key has `chmod 400`.

### 2. Install Dependencies

```bash
go mod download
npm install
```

### 3. Run Additive Migrations & Seeders

All existing PHP migrations share exact migration names and are safely skipped on an existing MySQL database. Running `migrate` executes only the 4 additive Go migrations (`workflow_*`, `go_*`, nullable RILT columns on `users`, and `menu_items`/`menu_item_role`):

```bash
go run . migrate
go run . db:seed
```

> **Warning:** Never run `migrate:fresh` against a shared PHP production/staging database.

---

## Development

### With Laravel Herd (HTTPS Proxy)

```bash
herd proxy mysql-dumper-go http://localhost:28980 --secure
```

`vite.config.ts` automatically detects Herd's TLS certificate for `mysql-dumper-go.test` and serves HTTPS HMR.

### Running Dev Processes

```bash
# All-in-one: Go Air HTTP server + Air queue worker + Vite HMR
npm run dev

# Or run separately:
npm run dev:server   # Go Air HTTP server + Vite HMR
npm run dev:queue    # Go Air queue/workflow worker (.air.queue.toml: --queue=mail,backups,default --concurrency=2)
go run . schedule:work
```

---

## CLI Commands

| Command | Description |
| --- | --- |
| `go run . serve` | Start the HTTP server (`SERVER_HOST`:`SERVER_PORT`) |
| `go run . queue:work --queue=mail,backups,default --concurrency=2` | Process queued mail jobs and backup workflow runs (production uses dedicated `--queue=mail,default` and `--queue=backups` Supervisor workers) |
| `go run . schedule:work` | Run scheduled tasks every minute |
| `go run . backups:dispatch-scheduled` | Dispatch automated backups due at the current UTC minute |
| `go run . backups:cleanup` | Apply GFS retention cleanup (preserves newest & locked backups) |
| `go run . backups:reconcile` | Recover stranded workflows & mark stuck backups as `Failed` |
| `go run . workflow:list` | List durable workflow runs |
| `go run . workflow:show <id>` | Inspect a workflow run and its step history |
| `go run . workflow:retry <id>` | Resume a failed workflow from the failed step |
| `go run . workflow:recover` | Wake overdue workflow runs |
| `go run . gelf:send-test-exception` | Send a test exception to the configured GELF/Graylog server to verify connectivity (requires `gelf` in `LOG_CHANNEL` or in `LOG_STACK` when `LOG_CHANNEL=stack`) |

---

## Verification & Testing

```bash
# Backend unit, workflow, destination (S3/SFTP), and feature tests
go test ./...
go vet ./...
go build ./...

# Frontend TypeScript & production build
npm run types:check
npm run build
```

---

## License

MIT
