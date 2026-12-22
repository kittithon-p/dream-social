#!/usr/bin/env bash
# Dream Social PostgreSQL backup: pg_dump (custom format) from the compose postgres service, optional upload to S3.
# Usage on the VPS (from the repo root):  scripts/ops/backup.sh            # local file only
#                                         BACKUP_S3_URI=s3://my-backups/dream-social scripts/ops/backup.sh
# Retention: keeps the newest BACKUP_KEEP local files (default 14). S3 retention belongs in a bucket lifecycle rule.
# Requires: docker compose; aws CLI only when BACKUP_S3_URI is set. Never prints credentials.
set -euo pipefail
cd "$(dirname "$0")/../.."
BACKUP_DIR=${BACKUP_DIR:-./var/backups}
BACKUP_KEEP=${BACKUP_KEEP:-14}
COMPOSE=${COMPOSE:-docker compose}
DB=${POSTGRES_DB:-dream_social}
USER_NAME=${POSTGRES_USER:-dream_social}
stamp=$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p "$BACKUP_DIR"
umask 077
file="$BACKUP_DIR/dream_social-$stamp.dump"
echo "[backup] dumping database $DB -> $file"
$COMPOSE exec -T postgres pg_dump -U "$USER_NAME" -d "$DB" --format=custom --compress=9 --no-owner > "$file.partial"
mv "$file.partial" "$file"
# Integrity check: the archive must list its table of contents.
$COMPOSE exec -T postgres pg_restore --list < "$file" > /dev/null
sha256=$( (command -v sha256sum >/dev/null && sha256sum "$file" || shasum -a 256 "$file") | awk '{print $1}')
echo "$sha256  $(basename "$file")" > "$file.sha256"
echo "[backup] ok size=$(wc -c < "$file" | tr -d ' ') sha256=$sha256"
# A failed upload must still leave the local backup recorded and old files pruned; the script fails at the end.
offsite=false
upload_failed=false
if [[ -n "${BACKUP_S3_URI:-}" ]]; then
  if aws s3 cp --only-show-errors --sse AES256 "$file" "$BACKUP_S3_URI/$(basename "$file")" &&
    aws s3 cp --only-show-errors --sse AES256 "$file.sha256" "$BACKUP_S3_URI/$(basename "$file").sha256"; then
    offsite=true
    echo "[backup] uploaded to $BACKUP_S3_URI"
  else
    upload_failed=true
  fi
fi
# Tell the app, so the setup page can say when the last backup was. A failure here must not lose the backup.
size=$(wc -c < "$file" | tr -d ' ')
$COMPOSE exec -T postgres psql -q -U "$USER_NAME" -d "$DB" -v ON_ERROR_STOP=1 \
  -c "INSERT INTO backup_runs (size_bytes, offsite) VALUES (${size:-0}, $offsite)" >/dev/null \
  || echo "[backup] warning: could not record the backup in the database" >&2

# Local retention
ls -1t "$BACKUP_DIR"/dream_social-*.dump 2>/dev/null | tail -n +$((BACKUP_KEEP + 1)) | while read -r old; do rm -f "$old" "$old.sha256"; done
if $upload_failed; then
  echo "[backup] FAILED: the off-site copy to $BACKUP_S3_URI did not work; the backup is only on this machine: $file" >&2
  exit 1
fi
