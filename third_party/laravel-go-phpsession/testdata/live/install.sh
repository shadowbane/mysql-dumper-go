#!/usr/bin/env bash
# Configures a throwaway Laravel 12/13 app as the PHP side of the live tests.
#
#   testdata/live/install.sh <laravel-app-dir> <sqlite-file> <encrypt:true|false>
#
# It points the app at Valkey/Redis on 127.0.0.1:6399 (never 6379), a shared
# SQLite users table, and adds /_t/* test routes. Run it only on a copy made
# for testing: it overwrites the app's .env.
set -euo pipefail

app=${1:?laravel app dir}
db=${2:?sqlite file}
encrypt=${3:-true}
here=$(cd "$(dirname "$0")" && pwd)

cat >"$app/.env" <<EOF
APP_NAME=Laravel
APP_ENV=local
APP_KEY=base64:cGhwc2Vzc2lvbi1saXZlLXRlc3Qta2V5LTMyYnl0ZXM=
APP_DEBUG=true
APP_URL=http://127.0.0.1:8013
LOG_CHANNEL=single
DB_CONNECTION=sqlite
DB_DATABASE=$db
SESSION_DRIVER=redis
SESSION_LIFETIME=120
SESSION_ENCRYPT=$encrypt
SESSION_COOKIE=myapp_session
SESSION_DOMAIN=null
SESSION_SERIALIZATION=php
CACHE_STORE=array
CACHE_PREFIX=
QUEUE_CONNECTION=sync
REDIS_CLIENT=phpredis
REDIS_HOST=127.0.0.1
REDIS_PORT=6399
REDIS_DB=0
REDIS_PREFIX=myapp_
EOF

# Laravel 13's skeleton hard-codes 'serialization' => 'json'.
sed -i.bak "s/'serialization' => 'json'/'serialization' => env('SESSION_SERIALIZATION', 'php')/" "$app/config/session.php"

# String (ULID) primary keys, as in the shared users table.
if ! grep -q "keyType = 'string'" "$app/app/Models/User.php"; then
	sed -i.bak "s/use HasFactory, Notifiable;/use HasFactory, Notifiable;\n\n    protected \$keyType = 'string';\n\n    public \$incrementing = false;/" "$app/app/Models/User.php"
fi

if ! grep -q "_t/whoami" "$app/routes/web.php"; then
	cat "$here/routes.php" >>"$app/routes/web.php"
fi

rm -f "$db"
hash=$(php -r 'echo password_hash("secret", PASSWORD_BCRYPT, ["cost" => 4]);')
sqlite3 "$db" <<EOF
CREATE TABLE users (id varchar primary key, name varchar, email varchar, email_verified_at datetime, password varchar, remember_token varchar, created_at datetime, updated_at datetime, deleted_at datetime);
INSERT INTO users (id, name, email, password) VALUES
  ('01JDXZ6V8Q2W3E4R5T6Y7U8I9A', 'Alice', 'alice@myapp.test', '$hash'),
  ('01JDXZ6V8Q2W3E4R5T6Y7U8I9B', 'Bob', 'bob@myapp.test', '$hash');
EOF

(cd "$app" && php artisan config:clear >/dev/null && php artisan route:clear >/dev/null)
echo "configured $app (SESSION_ENCRYPT=$encrypt)"
