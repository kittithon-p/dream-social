-- Operational alerts (internal/notify/alerts.go).

-- name: AlertClaimLongPauses :many
-- A pause that ends by itself is not reported, nor is the automatic hold of a broken account: its managers were told
-- about the account.
UPDATE queue_pauses SET alerted_at = now()
WHERE resumed_at IS NULL AND alerted_at IS NULL AND resume_at IS NULL AND paused_at < @paused_before
  AND NOT (paused_by_type = 'system' AND reason IN ('account_health', 'brand_archived'))
RETURNING id, workspace_id, brand_id, paused_at;

-- name: AlertEarlierStops :one
-- Emergency stops of exactly this scope that began before this one and are in force or younger than a quarter of an hour.
SELECT count(*) FROM queue_pauses e JOIN queue_pauses n ON n.id = @id
WHERE e.workspace_id = n.workspace_id AND e.is_emergency AND e.brand_id IS NOT DISTINCT FROM n.brand_id
  AND e.social_account_id IS NOT DISTINCT FROM n.social_account_id AND e.content_kind IS NOT DISTINCT FROM n.content_kind
  AND (e.paused_at, e.id) < (n.paused_at, n.id) AND (e.resumed_at IS NULL OR e.paused_at > now() - interval '15 minutes');

-- name: ListBrandArchivePauses :many
SELECT * FROM queue_pauses WHERE brand_id = @brand_id::uuid AND paused_by_type = 'system' AND reason = 'brand_archived' AND resumed_at IS NULL;
