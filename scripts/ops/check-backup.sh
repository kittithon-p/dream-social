#!/usr/bin/env bash
# Fails when the last recorded backup is too old, so that cron or systemd can tell somebody.
# Usage (from the repo root):  scripts/ops/check-backup.sh
#   MAX_AGE_HOURS=26   how old the newest backup may be (a daily backup plus two hours)
#   REQUIRE_OFFSITE=1  also fail when that backup stayed on this machine
set -euo pipefail
cd "$(dirname "$0")/../.."
MAX_AGE_HOURS=${MAX_AGE_HOURS:-26}
COMPOSE=${COMPOSE:-docker compose}
row=$($COMPOSE exec -T postgres psql -U "${POSTGRES_USER:-dream_social}" -d "${POSTGRES_DB:-dream_social}" -v ON_ERROR_STOP=1 -AtF ' ' \
  -c "SELECT floor(extract(epoch FROM now() - finished_at) / 3600), offsite FROM backup_runs ORDER BY finished_at DESC LIMIT 1") ||
  { echo "BACKUP CHECK FAILED: the database cannot be asked" >&2; exit 1; }
[[ -n "$row" ]] || { echo "BACKUP CHECK FAILED: no backup has ever been recorded" >&2; exit 1; }
read -r age offsite <<<"$row"
if (( age >= MAX_AGE_HOURS )); then
  echo "BACKUP CHECK FAILED: the last backup is $age hours old (limit $MAX_AGE_HOURS)" >&2; exit 1
fi
if [[ "${REQUIRE_OFFSITE:-0}" == 1 && "$offsite" != t ]]; then
  echo "BACKUP CHECK FAILED: the last backup stayed on this machine" >&2; exit 1
fi
echo "backup ok: $age hours old, off-site: $offsite"
