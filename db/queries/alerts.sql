-- Operational alerts (internal/notify/alerts.go).

-- name: AlertClaimLongPauses :many
-- A pause that ends by itself is not reported.
UPDATE queue_pauses SET alerted_at = now()
WHERE resumed_at IS NULL AND alerted_at IS NULL AND resume_at IS NULL AND paused_at < @paused_before
RETURNING id, workspace_id, brand_id, paused_at;

-- name: AlertRecentStops :one
-- Emergency stops of one scope that are in force or began within the last quarter of an hour, the new one included.
SELECT count(*) FROM queue_pauses WHERE workspace_id = @workspace_id AND brand_id IS NOT DISTINCT FROM sqlc.narg(brand_id) AND is_emergency
  AND (resumed_at IS NULL OR paused_at > now() - interval '15 minutes');
