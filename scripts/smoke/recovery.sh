#!/usr/bin/env bash
# Recovery smoke test against REAL processes (api, worker, scheduler), PostgreSQL, Redis and Mailpit.
# Proves: (A) queued tasks lost in Redis are re-queued from the PostgreSQL outbox and delivered exactly once;
#         (B) a SIGKILLed worker resumes pending work after restart.
# Prerequisites: `make build`, a migrated database with a user owner@sunnybooks.com, and an env file exporting
# DATABASE_URL, REDIS_URL, SMTP_* (pointing at Mailpit), HTTP_ADDR=127.0.0.1:18080, WORKER/SCHEDULER addrs.
# Usage: ENV_FILE=/tmp/ds-smoke.env PG_CONTAINER=ds-smoke-pg REDIS_CONTAINER=ds-smoke-redis REDIS_PASSWORD=rpw MAILPIT=http://127.0.0.1:58025 scripts/smoke/recovery.sh
# Never run against production: it flushes Redis and deletes outbox rows.
set -euo pipefail
: "${ENV_FILE:?}" "${PG_CONTAINER:?}" "${REDIS_CONTAINER:?}" "${REDIS_PASSWORD:?}" "${MAILPIT:?}"
set -a; source "$ENV_FILE"; set +a
case "$DATABASE_URL" in *127.0.0.1*|*localhost*) ;; *) echo "refusing: DATABASE_URL is not local"; exit 1;; esac
R="docker exec $REDIS_CONTAINER redis-cli -a $REDIS_PASSWORD --no-auth-warning"
PSQL="docker exec $PG_CONTAINER psql -U ds -d dream_social -Atc"
API="http://${HTTP_ADDR}/api/v1"
forgot() { curl -s -o /dev/null -H 'Content-Type: application/json' -d '{"email":"owner@sunnybooks.com"}' "$API/auth/password/forgot"; }
mails() { curl -s "$MAILPIT/api/v1/messages" | python3 -c 'import sys,json; print(json.load(sys.stdin)["total"])'; }
outbox() { $PSQL "select coalesce(string_agg(status||'='||n, ' '),'empty') from (select status, count(*) n from outbox_events group by 1) s"; }
pids=()
cleanup() { kill "${pids[@]}" 2>/dev/null || true; }
trap cleanup EXIT
$R FLUSHALL >/dev/null; curl -s -X DELETE "$MAILPIT/api/v1/messages" >/dev/null; $PSQL 'delete from outbox_events' >/dev/null
./bin/api serve >/tmp/ds-api.log 2>&1 & pids+=($!)
./bin/scheduler >/tmp/ds-scheduler.log 2>&1 & SCH=$!; pids+=($SCH)
sleep 2
echo '== A: Redis loses queued tasks while the worker is down'
forgot; forgot; sleep 4; echo "outbox: $(outbox)"
$R FLUSHALL >/dev/null; echo 'redis flushed'
$PSQL "update outbox_events set dispatched_at = now() - interval '2 hours' where status='dispatched'" >/dev/null
kill $SCH; sleep 1; ./bin/scheduler >/tmp/ds-scheduler2.log 2>&1 & pids+=($!)
sleep 4
./bin/worker >/tmp/ds-worker.log 2>&1 & WK=$!; pids+=($WK)
sleep 6
a_mails=$(mails); echo "outbox: $(outbox) | emails: $a_mails (expect 2)"
echo '== B: worker SIGKILLed, event created while down, worker restarted'
kill -9 $WK; wait $WK 2>/dev/null || true
forgot; sleep 4; echo "while down: $(outbox)"
./bin/worker >/tmp/ds-worker2.log 2>&1 & pids+=($!)
sleep 6
b_mails=$(mails); echo "after restart: $(outbox) | emails: $b_mails (expect 3)"
[[ "$a_mails" == 2 && "$b_mails" == 3 ]] && echo PASS || { echo FAIL; exit 1; }
