#!/bin/sh
set -e

if [ "$#" -eq 0 ] || [ "$1" = "supervisord" ]; then
    if [ "${AUTO_MIGRATE:-true}" = "true" ]; then
        /app/mysql-dumper-go migrate --force --seed
    fi
    exec /usr/bin/supervisord -n -c /etc/supervisor/supervisord.conf
fi

exec /app/mysql-dumper-go "$@"
