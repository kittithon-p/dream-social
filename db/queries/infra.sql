-- name: InsertIdempotencyKey :one
INSERT INTO idempotency_keys (scope, key, method, path, request_hash, expires_at) VALUES (@scope, @key, @method, @path, @request_hash, @expires_at)
ON CONFLICT (scope, key) DO NOTHING RETURNING *;

-- name: GetIdempotencyKey :one
SELECT * FROM idempotency_keys WHERE scope = $1 AND key = $2;

-- name: CompleteIdempotencyKey :exec
UPDATE idempotency_keys SET state = 'completed', status_code = @status_code, response_body = @response_body, response_headers = @response_headers WHERE id = @id;

-- name: DeleteIdempotencyKey :exec
DELETE FROM idempotency_keys WHERE id = $1;

-- name: DeleteExpiredIdempotencyKeys :execrows
DELETE FROM idempotency_keys WHERE expires_at < $1;

-- name: InsertOutboxEvent :one
-- A NULL available_at means "now" by the database clock, so app/DB clock skew cannot delay immediate events.
INSERT INTO outbox_events (trace_parent, workspace_id, topic, payload, available_at)
VALUES (sqlc.narg(trace_parent), sqlc.narg(workspace_id), @topic, @payload, COALESCE(sqlc.narg(available_at)::timestamptz, now())) RETURNING *;

-- ClaimOutboxBatch locks due rows; SKIP LOCKED lets several relays run without double-dispatching.
-- Webhook work has a batch of its own, so that however much of it is waiting, e-mail and publishing are not queued
-- behind it.
-- name: ClaimOutboxBatch :many
SELECT * FROM outbox_events WHERE status = 'pending' AND available_at <= now()
  AND topic NOT IN ('webhook.event', 'webhook.deliver', 'automation.webhook')
ORDER BY available_at, id LIMIT $1 FOR UPDATE SKIP LOCKED;

-- name: ClaimOutboxWebhookBatch :many
SELECT * FROM outbox_events WHERE status = 'pending' AND available_at <= now()
  AND topic IN ('webhook.event', 'webhook.deliver', 'automation.webhook')
ORDER BY available_at, id LIMIT $1 FOR UPDATE SKIP LOCKED;

-- DeferOutbox puts the same event back for later. attempts is capped so that waiting never gets an event declared dead.
-- name: DeferOutbox :exec
UPDATE outbox_events SET status = 'pending', available_at = now() + make_interval(secs => @seconds), dispatched_at = NULL,
  attempts = LEAST(attempts, 10) WHERE id = @id;

-- name: MarkOutboxDispatched :exec
UPDATE outbox_events SET status = 'dispatched', dispatched_at = now(), attempts = attempts + 1, last_error = NULL WHERE id = $1;

-- name: MarkOutboxRetry :exec
UPDATE outbox_events SET attempts = attempts + 1, last_error = @last_error, available_at = @available_at,
  status = CASE WHEN attempts + 1 >= @max_attempts THEN 'dead' ELSE 'pending' END WHERE id = @id;

-- name: GetOutboxEvent :one
SELECT * FROM outbox_events WHERE id = $1;

-- name: MarkOutboxProcessed :exec
UPDATE outbox_events SET status = 'processed', processed_at = now(), last_error = NULL WHERE id = $1;

-- name: MarkOutboxDead :exec
UPDATE outbox_events SET status = 'dead', last_error = @last_error WHERE id = @id AND status <> 'processed';

-- name: RecordOutboxError :exec
UPDATE outbox_events SET last_error = @last_error WHERE id = @id;

-- RequeueStaleDispatched returns events whose task may have been lost (e.g. Redis restart) to the relay.
-- name: RequeueStaleDispatched :execrows
UPDATE outbox_events SET status = 'pending', available_at = now() WHERE status = 'dispatched' AND dispatched_at < @before;

-- name: CountOutboxByStatus :many
SELECT status, count(*) AS total FROM outbox_events GROUP BY status;

-- name: DeleteProcessedOutboxBefore :execrows
DELETE FROM outbox_events WHERE status = 'processed' AND processed_at < $1;

-- name: GetSystemSetting :one
SELECT * FROM system_settings WHERE key = $1;

-- name: UpsertSystemSetting :exec
INSERT INTO system_settings (key, value, updated_by) VALUES (@key, @value, sqlc.narg(updated_by))
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = now();

-- MarkOutboxSending marks an event whose handler is about to do something that cannot be done twice (send an e-mail).
-- While that runs, a Redis that lost its data must not get the event queued a second time: the requeue for an emptied
-- Redis takes events dispatched up to an hour ahead, and this one lies further ahead. Should the process die now, the
-- ordinary stale requeue still picks it up, later.
-- name: MarkOutboxSending :exec
UPDATE outbox_events SET dispatched_at = now() + interval '65 minutes' WHERE id = $1 AND status = 'dispatched';
