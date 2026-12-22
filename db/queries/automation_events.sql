-- Event sources and helpers of internal/automation.

-- name: AutoListByTrigger :many
SELECT * FROM automations WHERE trigger_type = @trigger_type AND status = 'active' AND deleted_at IS NULL ORDER BY id;

-- name: AutoListTargetsSince :many
-- Targets of a brand that reached one of the statuses after the given instant.
SELECT t.id, t.post_id, t.status, t.updated_at, t.provider FROM post_targets t
WHERE t.workspace_id = @workspace_id AND t.brand_id = @brand_id AND t.status = ANY(@statuses::text[]) AND t.updated_at > @since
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
WHERE r.output ->> 'pending_schedule' = 'true' AND r.status IN ('succeeded', 'needs_review') AND r.started_at > @since
ORDER BY r.id LIMIT 200;

-- name: AutoGetRun :one
SELECT * FROM automation_runs WHERE workspace_id = @workspace_id AND id = @id;

-- name: AutoRestartRun :one
UPDATE automation_runs SET status = 'running', started_at = now(), finished_at = NULL, error = NULL WHERE id = @id AND status = 'failed' RETURNING *;

-- name: AutoSetAuthor :one
UPDATE automations SET updated_by_user_id = sqlc.narg(user_id), ai_authored = @ai_authored WHERE id = @id RETURNING *;

-- name: AutoLockRunningRun :one
-- Taken before a run's effects are written, so two executions of one run cannot both commit.
SELECT id FROM automation_runs WHERE id = @id AND status = 'running' FOR UPDATE;

-- name: AutoLockArticle :one
SELECT * FROM articles WHERE workspace_id = @workspace_id AND id = @id FOR UPDATE;

-- name: AutoLockRun :one
SELECT * FROM automation_runs WHERE id = @id FOR UPDATE;
