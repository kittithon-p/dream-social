#!/usr/bin/env bash
# Times the scheduler's jobs against the performance database and Redis of this machine.
set -euo pipefail
cd "$(dirname "$0")/../.."
dir="${TMPDIR:-/tmp}/dream-social-perf"
mkdir -p "$dir"
[ -f "$dir/key" ] || (umask 077 && printf 'v1:%s' "$(head -c 32 /dev/urandom | base64)" >"$dir/key")
uptime
DATABASE_URL="${PERF_DATABASE_URL:-postgres://test:test@127.0.0.1:55470/dream_social_perf?sslmode=disable}" \
  REDIS_URL="redis://127.0.0.1:55471/0" ENCRYPTION_KEYS="$(cat "$dir/key")" ENCRYPTION_ACTIVE_KEY=v1 APP_URL=http://127.0.0.1:18080 \
  MEDIA_LOCAL_DIR="$dir/media" ALLOW_MOCK_PROVIDER=true LOG_LEVEL=error go run ./scripts/perf/jobs
uptime
