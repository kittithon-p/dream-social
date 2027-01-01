-- Posting schedule of a brand: what a person edits (the engine's own queries are in scheduling.sql).

-- name: CountPostingSlots :one
SELECT count(*) FROM posting_slots WHERE brand_id = @brand_id;

-- name: InsertPostingSlot :execrows
INSERT INTO posting_slots (workspace_id, brand_id, social_account_id, weekday, local_time, timezone, content_kind, source, enabled)
VALUES (@workspace_id, @brand_id, sqlc.narg(social_account_id), @weekday, @local_time, @timezone, sqlc.narg(content_kind), 'manual', true)
ON CONFLICT DO NOTHING;

-- name: DeleteBrandPostingSlot :execrows
DELETE FROM posting_slots WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND id = @id;

-- name: DeleteAccountPostingRule :execrows
DELETE FROM posting_rules WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND social_account_id = @social_account_id::uuid;

-- Slot times and daily limits are meant in the brand's time zone, so they follow it when it changes.
-- name: SetAccountRuleZone :exec
UPDATE posting_rules SET timezone = @timezone WHERE brand_id = @brand_id AND social_account_id IS NOT NULL AND timezone <> @timezone;

-- name: SetPostingSlotZone :exec
UPDATE posting_slots SET timezone = @timezone WHERE brand_id = @brand_id AND timezone <> @timezone;

-- Posts waiting to go out, to show which of them a new blackout period or holiday covers.
-- name: ListBrandScheduledTargets :many
SELECT t.id, t.post_id, t.social_account_id, t.scheduled_at, t.status, p.title
FROM post_targets t JOIN posts p ON p.id = t.post_id
WHERE p.workspace_id = @workspace_id AND p.brand_id = @brand_id AND p.deleted_at IS NULL AND p.current_version_id = t.post_version_id
  AND t.status IN ('SCHEDULED', 'QUEUED', 'PAUSED') AND t.scheduled_at > now()
ORDER BY t.scheduled_at, t.id LIMIT sqlc.narg(row_limit);
