#!/bin/sh
# AgentBench-only PostgreSQL backup. Credentials come from the caller's protected
# environment: PGHOST/PGPORT/PGUSER/PGPASSWORD, or AGENTBENCH_DATABASE_URL as the
# server uses it. Never embed credentials in this file.
set -eu
BACKUP_DIR=${1:-/home/micu/agentbench/backups}
KEEP_DAYS=14

if [ -z "${PGUSER:-}" ] && [ -n "${AGENTBENCH_DATABASE_URL:-}" ]; then
	# The parts go to pg_dump as variables: a URL argument would show the password in ps.
	rest=${AGENTBENCH_DATABASE_URL#*://}
	credentials=${rest%@*}
	address=${rest##*@}
	host=${address%%/*}
	case $credentials$host in
	*%* | *\[*) echo "backup: escaped characters or IPv6 in AGENTBENCH_DATABASE_URL; set the PG* variables instead" >&2; exit 1 ;;
	esac
	PGUSER=${credentials%%:*}
	PGPASSWORD=${credentials#*:}
	PGHOST=${host%%:*}
	case $host in *:*) PGPORT=${host##*:} ;; *) PGPORT=5432 ;; esac
	PGDATABASE=${address#*/}
	PGDATABASE=${PGDATABASE%%\?*}
	export PGUSER PGPASSWORD PGHOST PGPORT PGDATABASE
fi

umask 077
mkdir -p "$BACKUP_DIR"
FILE=$BACKUP_DIR/agentbench-$(date -u +%Y%m%dT%H%M%SZ).dump
trap 'rm -f "$FILE.partial"' EXIT
pg_dump --format=custom --no-owner --no-acl --file="$FILE.partial" "${PGDATABASE:-agentbench}"
# A dump counts only once its table of contents can be read back.
pg_restore --list "$FILE.partial" | grep -q 'TABLE DATA public users '
mv "$FILE.partial" "$FILE"
echo "backup: wrote $FILE"
find "$BACKUP_DIR" -maxdepth 1 -type f -name 'agentbench-*.dump' -mtime +"$KEEP_DAYS" -delete
