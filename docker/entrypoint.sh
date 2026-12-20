#!/bin/sh
set -e

if [ "$#" -eq 0 ] || [ "$1" = "supervisord" ]; then
    exec /usr/bin/supervisord -n -c /etc/supervisor/supervisord.conf
fi

exec /app/mysql-dumper-go "$@"
