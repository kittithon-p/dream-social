#!/usr/bin/env bash
# Restore a backup made by backup.sh into a database. DESTRUCTIVE for the target database.
# Usage: scripts/ops/restore.sh var/backups/dream_social-20261221T000000Z.dump [target_db]
# Default target is a SCRATCH database (dream_social_restore_check) so restores can be rehearsed safely.
# Restoring over the live database requires RESTORE_CONFIRM=dream_social and stopping api/worker/scheduler first.
set -euo pipefail
cd "$(dirname "$0")/../.."
file=${1:?backup file required}
target=${2:-dream_social_restore_check}
COMPOSE=${COMPOSE:-docker compose}
USER_NAME=${POSTGRES_USER:-dream_social}
LIVE=${POSTGRES_DB:-dream_social}
[[ -f "$file" ]] || { echo "no such file: $file"; exit 1; }
if [[ -f "$file.sha256" ]]; then
  want=$(awk '{print $1}' "$file.sha256")
  got=$( (command -v sha256sum >/dev/null && sha256sum "$file" || shasum -a 256 "$file") | awk '{print $1}')
  [[ "$want" == "$got" ]] || { echo "checksum mismatch"; exit 1; }
fi
if [[ "$target" == "$LIVE" && "${RESTORE_CONFIRM:-}" != "$LIVE" ]]; then
  echo "refusing to overwrite the live database '$LIVE' without RESTORE_CONFIRM=$LIVE"; exit 1
fi
echo "[restore] recreating database $target"
$COMPOSE exec -T postgres dropdb -U "$USER_NAME" --if-exists --force "$target"
$COMPOSE exec -T postgres createdb -U "$USER_NAME" "$target"
$COMPOSE exec -T postgres pg_restore -U "$USER_NAME" -d "$target" --no-owner --exit-on-error < "$file"
tables=$($COMPOSE exec -T postgres psql -U "$USER_NAME" -d "$target" -Atc "select count(*) from information_schema.tables where table_schema='public'")
version=$($COMPOSE exec -T postgres psql -U "$USER_NAME" -d "$target" -Atc "select max(version_id) from goose_db_version where is_applied")
users=$($COMPOSE exec -T postgres psql -U "$USER_NAME" -d "$target" -Atc "select count(*) from users")
echo "[restore] ok database=$target tables=$tables migration_version=$version users=$users"
