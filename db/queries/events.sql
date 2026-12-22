-- name: EventsSavepoint :exec
SAVEPOINT events_emit;

-- name: EventsRelease :exec
RELEASE SAVEPOINT events_emit;

-- name: EventsRollback :exec
ROLLBACK TO SAVEPOINT events_emit;

-- EventsSubscribers are the live endpoints of a workspace that asked for an event of this brand, switched-off ones
-- included: what happens while an endpoint is off is recorded as skipped.
-- name: EventsSubscribers :many
SELECT * FROM webhooks WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (brand_id IS NULL OR brand_id = @brand_id) AND @event::text = ANY(events);

-- name: EventsGetHook :one
SELECT * FROM webhooks WHERE id = @id AND deleted_at IS NULL;

-- name: EventsInsertDelivery :one
INSERT INTO webhook_deliveries (workspace_id, direction, webhook_id, event, dedupe_key, payload_hash, payload, status)
VALUES (@workspace_id, 'outbound', @webhook_id, @event, @dedupe_key, @payload_hash, @payload, @status)
ON CONFLICT (webhook_id, dedupe_key) WHERE direction = 'outbound' DO NOTHING
RETURNING id;

-- name: EventsGetDelivery :one
SELECT * FROM webhook_deliveries WHERE id = @id AND direction = 'outbound';

-- name: EventsFinishDelivery :exec
UPDATE webhook_deliveries SET status = @status, response_status = sqlc.narg(response_status), error = sqlc.narg(error),
  attempts = attempts + 1, processed_at = now() WHERE id = @id;

-- name: EventsSkipDelivery :exec
UPDATE webhook_deliveries SET status = 'ignored', processed_at = now() WHERE id = @id;

-- name: EventsReopenDelivery :exec
UPDATE webhook_deliveries SET status = 'pending', error = NULL WHERE id = @id;

-- name: EventsInsertAttempt :exec
INSERT INTO webhook_attempts (delivery_id, ok, response_status, duration_ms, error)
VALUES (@delivery_id, @ok, sqlc.narg(response_status), @duration_ms, sqlc.narg(error));

-- name: EventsDeliveryOK :exec
UPDATE webhooks SET failure_count = 0, failing_since = NULL, retry_after = NULL WHERE id = @id;

-- name: EventsDeliveryFailed :one
UPDATE webhooks SET failure_count = failure_count + 1, failing_since = COALESCE(failing_since, now()) WHERE id = @id
RETURNING failure_count, failing_since;

-- name: EventsDisable :execrows
UPDATE webhooks SET active = false, disabled_at = now(), disabled_reason = @reason WHERE id = @id AND active;

-- name: EventsEnable :execrows
UPDATE webhooks SET active = true, disabled_at = NULL, disabled_reason = NULL, failure_count = 0, failing_since = NULL, retry_after = NULL,
  created_by = @created_by
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- Event endpoints are those without the automation event: automation's own endpoints are managed under automation.
-- name: EventsListHooks :many
SELECT * FROM webhooks WHERE workspace_id = @workspace_id AND deleted_at IS NULL AND NOT ('automation' = ANY(events))
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
ORDER BY created_at DESC;

-- name: EventsCountHooks :one
SELECT count(*) FROM webhooks WHERE workspace_id = @workspace_id AND deleted_at IS NULL AND NOT ('automation' = ANY(events));

-- name: EventsCreateHook :one
INSERT INTO webhooks (id, workspace_id, brand_id, name, url, events, secret_enc, created_by)
VALUES (@id, @workspace_id, sqlc.narg(brand_id), @name, @url, @events, @secret_enc, @created_by)
RETURNING *;

-- name: EventsDeleteHook :execrows
UPDATE webhooks SET deleted_at = now(), active = false WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: EventsRotateSecret :exec
UPDATE webhooks SET previous_secret_enc = secret_enc, previous_secret_expires_at = @expires_at, secret_enc = @secret_enc WHERE id = @id;

-- name: EventsListDeliveries :many
SELECT * FROM webhook_deliveries WHERE webhook_id = @webhook_id AND direction = 'outbound'
  AND (sqlc.narg(cursor_id)::uuid IS NULL OR id < sqlc.narg(cursor_id)::uuid)
ORDER BY id DESC LIMIT @row_limit;

-- name: EventsListAttempts :many
SELECT * FROM webhook_attempts WHERE delivery_id = ANY(@delivery_ids::uuid[]) ORDER BY delivery_id, at;

-- name: EventsMemberHasAllBrands :one
SELECT EXISTS (SELECT 1 FROM workspace_members m JOIN role_permissions rp ON rp.role_id = m.role_id
  WHERE m.workspace_id = @workspace_id AND m.user_id = @user_id AND m.status = 'active' AND m.all_brands
    AND rp.permission_key = @permission_key);

-- name: EventsDeliveryByKey :one
SELECT * FROM webhook_deliveries WHERE webhook_id = @webhook_id AND dedupe_key = @dedupe_key AND direction = 'outbound';

-- name: EventsPause :exec
UPDATE webhooks SET retry_after = @retry_after WHERE id = @id;
