-- name: GetPostingRule :one
SELECT * FROM posting_rules WHERE brand_id = @brand_id AND social_account_id IS NOT DISTINCT FROM sqlc.narg(social_account_id);

-- name: ListPostingRules :many
SELECT * FROM posting_rules WHERE workspace_id = $1 AND brand_id = $2 ORDER BY social_account_id NULLS FIRST;

-- name: UpsertPostingRule :one
INSERT INTO posting_rules (workspace_id, brand_id, social_account_id, timezone, min_interval_minutes, daily_post_limit, reels_min_lead_minutes, duplicate_window_days, block_expired_content, blackouts, holidays)
VALUES (@workspace_id, @brand_id, sqlc.narg(social_account_id), @timezone, @min_interval_minutes, @daily_post_limit, @reels_min_lead_minutes, @duplicate_window_days, @block_expired_content, @blackouts, @holidays)
ON CONFLICT (brand_id, social_account_id) DO UPDATE SET timezone = EXCLUDED.timezone, min_interval_minutes = EXCLUDED.min_interval_minutes,
  daily_post_limit = EXCLUDED.daily_post_limit, reels_min_lead_minutes = EXCLUDED.reels_min_lead_minutes, duplicate_window_days = EXCLUDED.duplicate_window_days,
  block_expired_content = EXCLUDED.block_expired_content, blackouts = EXCLUDED.blackouts, holidays = EXCLUDED.holidays
RETURNING *;

-- name: ListPostingSlots :many
SELECT * FROM posting_slots WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND enabled
  AND (social_account_id IS NULL OR sqlc.narg(social_account_id)::uuid IS NULL OR social_account_id = sqlc.narg(social_account_id)::uuid)
ORDER BY weekday, local_time;

-- name: ListAllPostingSlots :many
SELECT * FROM posting_slots WHERE workspace_id = $1 AND brand_id = $2 ORDER BY weekday, local_time;

-- name: CreatePostingSlot :one
INSERT INTO posting_slots (workspace_id, brand_id, social_account_id, weekday, local_time, timezone, content_kind, source, enabled)
VALUES (@workspace_id, @brand_id, sqlc.narg(social_account_id), @weekday, @local_time, @timezone, sqlc.narg(content_kind), @source, true) RETURNING *;

-- name: DeletePostingSlot :execrows
DELETE FROM posting_slots WHERE workspace_id = $1 AND id = $2;

-- name: UpsertPostSchedule :one
INSERT INTO post_schedules (workspace_id, brand_id, post_id, mode, scheduled_at, local_date, local_time, timezone, recurrence_rule, recurrence_until, next_run_at, priority, active, created_by)
VALUES (@workspace_id, @brand_id, @post_id, @mode, sqlc.narg(scheduled_at), sqlc.narg(local_date), sqlc.narg(local_time), @timezone, sqlc.narg(recurrence_rule), sqlc.narg(recurrence_until),
  sqlc.narg(next_run_at), @priority, true, sqlc.narg(created_by))
ON CONFLICT (post_id) WHERE active DO UPDATE SET mode = EXCLUDED.mode, scheduled_at = EXCLUDED.scheduled_at, local_date = EXCLUDED.local_date,
  local_time = EXCLUDED.local_time, timezone = EXCLUDED.timezone, recurrence_rule = EXCLUDED.recurrence_rule, recurrence_until = EXCLUDED.recurrence_until,
  next_run_at = EXCLUDED.next_run_at, priority = EXCLUDED.priority
RETURNING *;

-- name: GetActiveSchedule :one
SELECT * FROM post_schedules WHERE post_id = $1 AND active;

-- name: DeactivateSchedule :exec
UPDATE post_schedules SET active = false WHERE post_id = $1 AND active;

-- name: CreateQueuePause :one
INSERT INTO queue_pauses (workspace_id, brand_id, social_account_id, content_kind, reason, is_emergency, paused_by_type, paused_by_user_id, resume_at)
VALUES (@workspace_id, sqlc.narg(brand_id), sqlc.narg(social_account_id), sqlc.narg(content_kind), @reason, @is_emergency, @paused_by_type, sqlc.narg(paused_by_user_id), sqlc.narg(resume_at))
RETURNING *;

-- name: ListActivePauses :many
SELECT * FROM queue_pauses WHERE workspace_id = $1 AND resumed_at IS NULL AND (resume_at IS NULL OR resume_at > now()) ORDER BY paused_at DESC;

-- name: ResumeQueuePause :execrows
UPDATE queue_pauses SET resumed_at = now(), resumed_by = sqlc.narg(resumed_by) WHERE workspace_id = @workspace_id AND id = @id AND resumed_at IS NULL;

-- name: ResumeExpiredPauses :execrows
UPDATE queue_pauses SET resumed_at = now() WHERE resumed_at IS NULL AND resume_at IS NOT NULL AND resume_at <= now();

-- LockAccountSchedule serialises slot reservation per social account inside the caller's transaction.
-- name: LockAccountSchedule :exec
SELECT pg_advisory_xact_lock(hashtextextended('ds:schedule:' || (sqlc.arg(social_account_id)::uuid)::text, 0));
-- ResumeExpiredPausesReturning ends pauses whose resume_at passed and returns them so the engine can reschedule
-- the targets they held.
-- name: ResumeExpiredPausesReturning :many
UPDATE queue_pauses SET resumed_at = now() WHERE resumed_at IS NULL AND resume_at IS NOT NULL AND resume_at <= now() RETURNING *;

-- name: ResumeOneExpiredPause :one
UPDATE queue_pauses SET resumed_at = now() WHERE id = (SELECT p.id FROM queue_pauses p WHERE p.resumed_at IS NULL AND p.resume_at IS NOT NULL
  AND p.resume_at <= now() AND p.id <> ALL(@skip::uuid[]) ORDER BY p.resume_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING *;

-- AccountTargetTimes lists the effective times (published_at, else scheduled_at) of an account's live targets in a
-- window, excluding every target of one post (its own targets and superseded versions). Used by the posting rules.
-- name: AccountTargetTimes :many
SELECT t.id, t.post_id, COALESCE(t.published_at, t.scheduled_at)::timestamptz AS effective_at, t.content_format FROM post_targets t
WHERE t.social_account_id = @social_account_id AND t.post_id <> @exclude_post_id
  AND t.status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PUBLISHED', 'PAUSED', 'UNKNOWN')
  AND COALESCE(t.published_at, t.scheduled_at) BETWEEN @from_at::timestamptz AND @to_at::timestamptz
ORDER BY 3;

-- name: BrandZone :one
-- The time zone that applies to a brand: its own, else its workspace's.
SELECT COALESCE(NULLIF(b.timezone, ''), NULLIF(w.timezone, ''), 'UTC')::text FROM brands b JOIN workspaces w ON w.id = b.workspace_id WHERE b.id = @brand_id;
