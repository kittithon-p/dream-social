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
