#!/usr/bin/env bash
# Starts (or stops) the api and the mcp-server against the performance database, on their own ports. Local only.
#   scripts/perf/stack.sh start|stop
# PERF_DATABASE_URL and PERF_REDIS_URL must point at this machine.
set -euo pipefail
cd "$(dirname "$0")/../.."
dir="${TMPDIR:-/tmp}/dream-social-perf"
mkdir -p "$dir"

stop() {
  for f in "$dir"/*.pid; do
    [ -f "$f" ] || continue
    kill "$(cat "$f")" 2>/dev/null || true
    rm -f "$f"
  done
}

[ "${1:-}" = stop ] && { stop; exit 0; }
[ "${1:-}" = start ] || { echo "usage: $0 start|stop" >&2; exit 2; }

db="${PERF_DATABASE_URL:-postgres://test:test@127.0.0.1:55470/dream_social_perf?sslmode=disable}"
redis="${PERF_REDIS_URL:-redis://127.0.0.1:55471/0}"
case "$db" in *@127.0.0.1:*/*_perf* | *@localhost:*/*_perf*) ;; *) echo "refusing: PERF_DATABASE_URL must be a local *_perf database" >&2; exit 2 ;; esac
case "$redis" in redis://127.0.0.1:* | redis://localhost:*) ;; *) echo "refusing: PERF_REDIS_URL must be local" >&2; exit 2 ;; esac

stop
sleep 1
for port in 18080 18083; do
  curl -s -o /dev/null "http://127.0.0.1:$port/healthz" && { echo "port $port is already in use: stop that server first" >&2; exit 1; }
done
go build -o "$dir" ./cmd/api ./cmd/mcp-server
[ -f "$dir/key" ] || (umask 077 && printf 'v1:%s' "$(head -c 32 /dev/urandom | base64)" >"$dir/key")
# exec, so that the pid file holds the server itself and not a shell around it.
run() {
  exec env -i HOME="$HOME" PATH="$PATH" DATABASE_URL="$db" REDIS_URL="$redis" ENCRYPTION_KEYS="$(cat "$dir/key")" ENCRYPTION_ACTIVE_KEY=v1 \
    APP_URL=http://127.0.0.1:18080 HTTP_ADDR=127.0.0.1:18080 MCP_ADDR=127.0.0.1:18083 MEDIA_LOCAL_DIR="$dir/media" COOKIE_SECURE=false \
    ALLOW_MOCK_PROVIDER=true LOG_LEVEL=warn "$@"
}
run "$dir/api" serve >"$dir/api.log" 2>&1 &
echo $! >"$dir/api.pid"
run "$dir/mcp-server" >"$dir/mcp.log" 2>&1 &
echo $! >"$dir/mcp.pid"
for port in 18080 18083; do
  for _ in $(seq 1 60); do curl -sf "http://127.0.0.1:$port/healthz" >/dev/null && break; sleep 1; done
  curl -sf "http://127.0.0.1:$port/healthz" >/dev/null || { echo "port $port did not come up; see $dir" >&2; exit 1; }
done
echo "api :18080 and mcp-server :18083 are up; logs in $dir"
