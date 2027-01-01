-- Event sources and helpers of internal/automation.

-- name: AutoListByTrigger :many
SELECT * FROM automations WHERE trigger_type = @trigger_type AND status = 'active' AND deleted_at IS NULL ORDER BY id;

-- name: AutoListTargetsSince :many
-- Targets of a brand that reached one of the statuses after the given instant and that the rule has not run for. The
-- ones it has are left out, so that they do not take the places of those behind them.
SELECT t.id, t.post_id, t.status, t.updated_at, t.provider FROM post_targets t
WHERE t.workspace_id = @workspace_id AND t.brand_id = @brand_id AND t.status = ANY(@statuses::text[]) AND t.updated_at > @since
  AND NOT EXISTS (SELECT 1 FROM automation_runs r WHERE r.automation_id = @automation_id
    AND r.dedupe_key = 'target:' || t.id::text || ':' || t.status AND r.status <> 'running')
ORDER BY t.updated_at LIMIT 200;

-- name: AutoListExpiringTokens :many
SELECT a.id, a.display_name, a.provider, c.expires_at FROM social_accounts a JOIN social_credentials c ON c.social_account_id = a.id
WHERE a.workspace_id = @workspace_id AND a.brand_id = @brand_id AND a.deleted_at IS NULL AND a.status <> 'disabled'
  AND c.expires_at IS NOT NULL AND c.expires_at <= @before::timestamptz;

-- name: AutoListExpiringArticles :many
SELECT * FROM articles WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND status = 'published'
  AND expires_at > @now::timestamptz AND expires_at <= @before::timestamptz ORDER BY expires_at LIMIT 200;

-- name: AutoRunByPost :one
SELECT * FROM automation_runs WHERE workspace_id = @workspace_id AND output ->> 'post_id' = @post_id::text ORDER BY started_at LIMIT 1;

-- name: AutoListPendingSchedules :many
-- Only runs that can move now: the rule is active and the post is no longer waiting for approval.
SELECT r.* FROM automation_runs r JOIN automations a ON a.id = r.automation_id AND a.status = 'active' AND a.deleted_at IS NULL
  JOIN posts p ON p.id = (r.output ->> 'post_id')::uuid AND p.status NOT IN ('DRAFT', 'PENDING_REVIEW')
WHERE r.output ->> 'pending_schedule' = 'true' AND r.status IN ('succeeded', 'needs_review')
  AND (r.started_at > @since OR r.output ->> 'schedule_at' IS NOT NULL) -- a deadline can be months away
ORDER BY r.id LIMIT 200;

-- name: AutoGetRun :one
SELECT * FROM automation_runs WHERE workspace_id = @workspace_id AND id = @id;

-- name: AutoRestartRun :one
UPDATE automation_runs SET status = 'running', started_at = now(), finished_at = NULL, error = NULL WHERE id = @id AND status = 'failed' RETURNING *;

-- name: AutoSetAuthor :one
UPDATE automations SET updated_by_user_id = sqlc.narg(user_id), ai_authored = @ai_authored, by_api_key = @by_api_key WHERE id = @id RETURNING *;

-- name: MarkPostByKeyRule :exec
UPDATE posts SET by_key_rule = true WHERE workspace_id = @workspace_id AND id = @id;

-- name: AutoLockRunningRun :one
-- Taken before a run's effects are written, so two executions of one run cannot both commit.
SELECT id FROM automation_runs WHERE id = @id AND status = 'running' FOR UPDATE;

-- name: AutoLockArticle :one
SELECT * FROM articles WHERE workspace_id = @workspace_id AND id = @id FOR UPDATE;

-- name: AutoLockRun :one
SELECT * FROM automation_runs WHERE id = @id FOR UPDATE;

-- name: AutoGetByID :one
-- Inbound webhooks only: the rule id selects the secret, the workspace comes from the row.
SELECT * FROM automations WHERE id = @id AND deleted_at IS NULL;

-- name: AutoSetWebhookSecret :exec
UPDATE automations SET webhook_secret_prev_enc = webhook_secret_enc, webhook_secret_prev_expires_at = sqlc.narg(previous_expires_at),
  webhook_secret_enc = sqlc.narg(webhook_secret_enc) WHERE id = @id;

-- name: AutoListLatestMetrics :many
-- The newest real (never simulated) numbers of each published target of a brand, fetched after the given instant.
SELECT DISTINCT ON (s.post_target_id) s.post_target_id, t.post_id, s.impressions, s.reach, s.views, s.likes, s.comments, s.shares, s.engagements
FROM analytics_snapshots s JOIN post_targets t ON t.id = s.post_target_id
WHERE s.workspace_id = @workspace_id AND s.brand_id = @brand_id AND NOT s.is_simulated AND s.fetched_at > @fetched_after
  AND t.published_at > @published_after
ORDER BY s.post_target_id, s.metric_date DESC;

-- name: AutoReminderExists :one
-- A reminder that was made stays made, also after a person cancelled or deleted it. Only one that was stopped because
-- its article was withdrawn may be made again.
SELECT EXISTS (SELECT 1 FROM automation_runs r
  WHERE r.workspace_id = @workspace_id AND r.output ->> 'reminder_key' = @reminder_key::text
    AND NOT EXISTS (SELECT 1 FROM audit_logs l WHERE l.workspace_id = r.workspace_id AND l.target_type = 'post' AND l.target_id = r.output ->> 'post_id'
      AND l.action = 'post.source_sync' AND l.metadata ->> 'removed' = 'true' AND (l.metadata ->> 'stopped_targets')::int > 0));
