#!/bin/sh
set -eu

: "${REPLICATION_PASSWORD:?REPLICATION_PASSWORD is required}"
data_root=/var/lib/postgresql/data
if [ "$(id -u)" -eq 0 ]; then
    chown postgres:postgres "$data_root"
    exec gosu postgres /bin/sh "$0"
fi

umask 077
passfile="$data_root/replication.pgpass"
# libpq password files escape backslashes and colons.
escaped_password=$(printf '%s' "$REPLICATION_PASSWORD" | sed 's/\\/\\\\/g; s/:/\\:/g')
printf 'db:5432:replication:marketplace_replicator:%s\n' "$escaped_password" > "$passfile"
chmod 600 "$passfile"
conninfo="host=db port=5432 user=marketplace_replicator application_name=marketplace-replica passfile=$passfile"

if [ ! -f "$PGDATA/PG_VERSION" ]; then
    if [ -e "$PGDATA" ]; then
        echo "Refusing to overwrite existing incomplete replica directory: $PGDATA" >&2
        exit 1
    fi
    backup=$(mktemp -d "$data_root/basebackup.XXXXXX")
    trap 'rm -rf -- "$backup"' EXIT
    echo "Creating standby from primary with pg_basebackup"
    pg_basebackup --dbname="$conninfo" --pgdata="$backup" --wal-method=stream --write-recovery-conf --no-password
    mv "$backup" "$PGDATA"
    trap - EXIT
fi

if [ ! -f "$PGDATA/standby.signal" ]; then
    echo "Refusing to start replica without standby.signal" >&2
    exit 1
fi

exec docker-entrypoint.sh postgres -c hot_standby=on -c "primary_conninfo=$conninfo"
