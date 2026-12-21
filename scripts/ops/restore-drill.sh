#!/usr/bin/env bash
# Monthly restore drill (DEPLOYMENT.md): back up the live DB, restore it into a scratch database, compare row counts.
set -euo pipefail
cd "$(dirname "$0")/../.."
COMPOSE=${COMPOSE:-docker compose}
USER_NAME=${POSTGRES_USER:-dream_social}
LIVE=${POSTGRES_DB:-dream_social}
scripts/ops/backup.sh
latest=$(ls -1t ${BACKUP_DIR:-./var/backups}/dream_social-*.dump | head -1)
scripts/ops/restore.sh "$latest" dream_social_restore_check
q="select string_agg(t || '=' || n, ' ' order by t) from (select 'users' t, count(*) n from users union all select 'workspaces', count(*) from workspaces union all select 'brands', count(*) from brands union all select 'audit_logs', count(*) from audit_logs) s"
live=$($COMPOSE exec -T postgres psql -U "$USER_NAME" -d "$LIVE" -Atc "$q")
copy=$($COMPOSE exec -T postgres psql -U "$USER_NAME" -d dream_social_restore_check -Atc "$q")
echo "live: $live"; echo "copy: $copy"
$COMPOSE exec -T postgres dropdb -U "$USER_NAME" --if-exists --force dream_social_restore_check
[[ "$live" == "$copy" ]] && echo "RESTORE DRILL PASS" || { echo "RESTORE DRILL FAIL"; exit 1; }
