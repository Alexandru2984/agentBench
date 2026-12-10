#!/bin/sh
# AgentBench-only PostgreSQL backup. Requires PGHOST/PGPORT/PGUSER/PGPASSWORD
# in the caller's protected environment; never embed credentials in this file.
set -eu
BACKUP_DIR=${1:-/home/micu/agentbench/backups}
umask 077
mkdir -p "$BACKUP_DIR"
TIMESTAMP=$(date -u +%Y%m%dT%H%M%SZ)
pg_dump --format=custom --no-owner --no-acl --file="$BACKUP_DIR/agentbench-$TIMESTAMP.dump" agentbench
find "$BACKUP_DIR" -maxdepth 1 -type f -name 'agentbench-*.dump' -mtime +14 -delete
