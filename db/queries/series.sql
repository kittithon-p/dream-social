-- Recurring posts.

-- name: CreateSeries :one
INSERT INTO post_series (workspace_id, brand_id, source_post_id, source_version_id, timezone, rule, created_by, made_by_ai, skips_approval, by_api_key)
VALUES (@workspace_id, @brand_id, @source_post_id, @source_version_id, @timezone, @rule, @created_by, @made_by_ai, @skips_approval, @by_api_key) RETURNING *;

-- name: CreateOccurrence :exec
INSERT INTO post_occurrences (series_id, workspace_id, local_at, due_at) VALUES (@series_id, @workspace_id, @local_at, @due_at)
ON CONFLICT (series_id, local_at) DO NOTHING;

-- name: GetSeries :one
SELECT * FROM post_series WHERE workspace_id = @workspace_id AND id = @id;

-- name: LockSeries :one
SELECT * FROM post_series WHERE id = @id FOR UPDATE;

-- Saving blackout periods or holidays holds the series of the brand that still have times to schedule, so that none is
-- made or scheduled between the old periods and the mark that spares it the new ones.
-- name: LockBrandSeries :many
SELECT s.id FROM post_series s WHERE s.workspace_id = @workspace_id AND s.brand_id = @brand_id
  AND EXISTS (SELECT 1 FROM post_occurrences o WHERE o.series_id = s.id AND o.state IN ('planned', 'waiting'))
ORDER BY s.id FOR UPDATE;

-- Times of repeating posts that still have to be scheduled, once per account: a planned one goes to the accounts of the
-- source that are still connected and repeats the source, a waiting one is its copy that is not scheduled yet.
-- name: ListBrandComingOccurrences :many
SELECT o.id, o.due_at, o.ignore_periods, o.state, s.id AS series_id, s.state AS series_state, p.status AS post_status,
  p.id AS post_id, p.title, t.social_account_id
FROM post_series s JOIN post_occurrences o ON o.series_id = s.id AND o.state = 'planned'
JOIN posts p ON p.id = s.source_post_id JOIN post_targets t ON t.post_version_id = s.source_version_id
JOIN social_accounts a ON a.id = t.social_account_id AND a.status <> 'disabled'
WHERE s.workspace_id = @workspace_id AND s.brand_id = @brand_id AND o.due_at > now()
  AND p.deleted_at IS NULL AND (p.expires_at IS NULL OR p.expires_at >= o.due_at)
UNION ALL
SELECT o.id, o.due_at, o.ignore_periods, o.state, s.id AS series_id, s.state AS series_state, p.status AS post_status,
  p.id AS post_id, p.title, t.social_account_id
FROM post_series s JOIN post_occurrences o ON o.series_id = s.id AND o.state = 'waiting'
JOIN posts p ON p.id = o.post_id JOIN post_targets t ON t.post_version_id = p.current_version_id
JOIN social_accounts a ON a.id = t.social_account_id AND a.status <> 'disabled'
WHERE s.workspace_id = @workspace_id AND s.brand_id = @brand_id AND o.due_at > now()
  AND p.deleted_at IS NULL AND p.status IN ('DRAFT', 'PENDING_REVIEW', 'APPROVED') AND (p.expires_at IS NULL OR p.expires_at >= o.due_at);

-- name: KeepThroughPeriods :exec
UPDATE post_occurrences SET ignore_periods = true WHERE workspace_id = @workspace_id AND id = ANY(@ids::uuid[]);

-- name: ListSeries :many
SELECT s.* FROM post_series s WHERE s.workspace_id = @workspace_id
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR s.brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND (sqlc.narg(post_id)::uuid IS NULL OR s.source_post_id = sqlc.narg(post_id)::uuid
    OR EXISTS (SELECT 1 FROM post_occurrences o WHERE o.series_id = s.id AND o.post_id = sqlc.narg(post_id)::uuid))
ORDER BY s.created_at DESC LIMIT 100;

-- name: ListOccurrences :many
SELECT * FROM post_occurrences WHERE series_id = @series_id ORDER BY due_at;

-- name: CountOccurrences :many
SELECT series_id, state, count(*) AS n, min(due_at)::timestamptz AS first_at FROM post_occurrences
WHERE series_id = ANY(@series_ids::uuid[]) GROUP BY series_id, state;

-- name: SetSeriesState :exec
UPDATE post_series SET state = @state, pause_reason = @pause_reason WHERE id = @id;

-- Whoever changes what a series says, or takes it over, answers for its posts from then on: the approval rules
-- compare against that person, only that person's own right to publish spares its posts an approval, and a series an AI
-- touched stays one.
-- name: SetSeriesSource :exec
UPDATE post_series SET source_version_id = @source_version_id, created_by = @created_by, skips_approval = @skips_approval, made_by_ai = made_by_ai OR @by_ai::boolean, by_api_key = @by_api_key WHERE id = @id;

-- name: SetSeriesOwner :exec
UPDATE post_series SET created_by = @created_by, skips_approval = @skips_approval, made_by_ai = made_by_ai OR @by_ai::boolean, by_api_key = by_api_key OR @by_api_key::boolean WHERE id = @id;

-- name: SetOccurrence :exec
UPDATE post_occurrences SET state = @state, reason_code = @reason_code, post_id = COALESCE(sqlc.narg(post_id), post_id) WHERE id = @id;

-- Series that may have something to create: the window is 28 days and at most 10 posts waiting to go out.
-- name: SeriesWithDueOccurrences :many
SELECT DISTINCT s.id FROM post_series s JOIN post_occurrences o ON o.series_id = s.id
WHERE s.state = 'active' AND o.state = 'planned' AND o.due_at <= @until::timestamptz;

-- name: CountOpenOccurrences :one
SELECT count(*) FROM post_occurrences WHERE series_id = @series_id AND state IN ('waiting', 'scheduled') AND due_at > @at_time::timestamptz;

-- name: PlannedOccurrences :many
SELECT * FROM post_occurrences WHERE series_id = @series_id AND state = 'planned' AND due_at <= @until::timestamptz
ORDER BY due_at LIMIT @row_limit;

-- name: WaitingOccurrences :many
SELECT o.id, o.series_id, o.due_at, o.post_id, s.workspace_id, s.brand_id, s.created_by, p.status AS post_status,
  p.approved_version_id, p.current_version_id, p.deleted_at
FROM post_occurrences o JOIN post_series s ON s.id = o.series_id LEFT JOIN posts p ON p.id = o.post_id
WHERE o.state = 'waiting'
ORDER BY o.due_at LIMIT 500;

-- Times that will not be published: missed, or skipped by a rule. A rejection was a person's own act.
-- name: ClaimMissedOccurrences :many
UPDATE post_occurrences o SET notified_at = now() FROM post_series s
WHERE o.series_id = s.id AND o.state IN ('missed', 'skipped') AND o.reason_code <> 'rejected' AND o.notified_at IS NULL
RETURNING s.workspace_id, s.brand_id;

-- name: CancelPlannedOccurrences :exec
UPDATE post_occurrences SET state = 'cancelled' WHERE series_id = @series_id AND state = 'planned';

-- Posts of the series that have not (entirely) gone out, by what became of the post, not by its planned time.
-- name: OpenOccurrencePosts :many
SELECT o.id, o.post_id, p.status FROM post_occurrences o JOIN posts p ON p.id = o.post_id
WHERE o.series_id = @series_id AND o.state <> 'cancelled' AND p.deleted_at IS NULL
  AND p.status IN ('DRAFT', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'SCHEDULED', 'QUEUED', 'PAUSED', 'PARTIALLY_PUBLISHED');

-- name: LockOccurrence :one
SELECT * FROM post_occurrences WHERE id = @id FOR UPDATE;

-- name: SeriesOfPosts :many
SELECT o.post_id, o.series_id FROM post_occurrences o WHERE o.post_id = ANY(@post_ids::uuid[])
UNION SELECT s.source_post_id, s.id FROM post_series s WHERE s.source_post_id = ANY(@post_ids::uuid[]) AND s.state <> 'stopped';

-- Series of a brand that still make posts.
-- name: CountLiveSeries :one
SELECT count(*) FROM post_series s WHERE s.brand_id = @brand_id AND s.state <> 'stopped'
  AND EXISTS (SELECT 1 FROM post_occurrences o WHERE o.series_id = s.id AND o.state = 'planned');

-- One creation at a time per brand, so that the limit holds.
-- name: LockSeriesCreation :exec
SELECT pg_advisory_xact_lock(hashtextextended('post_series:' || @brand_id::text, 0));

-- name: VersionWrittenByAI :one
-- True when an AI client, the API key of an AI agent or an automation wrote this version.
SELECT (v.created_by_type IN ('mcp_oauth', 'automation') OR COALESCE(k.is_ai_agent, false))::boolean AS by_ai
FROM post_versions v LEFT JOIN api_keys k ON k.id = v.created_by_api_key_id WHERE v.id = @id;
