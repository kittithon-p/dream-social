-- Actions on many posts, and deleting published ones.

-- name: BulkArticlePosts :many
-- Posts of an article that still have something to stop.
SELECT p.id, p.brand_id, p.title, p.status,
  count(*) FILTER (WHERE t.status IN ('DRAFT', 'PENDING_REVIEW', 'APPROVED', 'SCHEDULED', 'QUEUED', 'PAUSED'))::int AS open_targets,
  count(*) FILTER (WHERE t.status IN ('SCHEDULED', 'QUEUED', 'PAUSED'))::int AS scheduled_targets
FROM posts p JOIN post_targets t ON t.post_id = p.id AND t.post_version_id = p.current_version_id
WHERE p.workspace_id = @workspace_id AND p.article_id = @article_id AND p.deleted_at IS NULL
GROUP BY p.id
HAVING count(*) FILTER (WHERE t.status IN ('SCHEDULED', 'QUEUED', 'PAUSED')) > 0
ORDER BY p.created_at LIMIT 200;

-- name: BulkArticle :one
SELECT id, brand_id, title FROM articles WHERE workspace_id = @workspace_id AND id = @id;

-- name: TargetMarkRemoved :execrows
UPDATE post_targets SET removed_at = now() WHERE id = @id AND status = 'PUBLISHED' AND removed_at IS NULL;

-- name: BulkOverduePosts :many
-- Posts held by a pause whose time has passed.
SELECT DISTINCT t.post_id FROM post_targets t JOIN posts p ON p.id = t.post_id AND p.deleted_at IS NULL
WHERE t.workspace_id = @workspace_id AND t.status = 'PAUSED' AND t.scheduled_at < now()
  AND (sqlc.narg(brand_id)::uuid IS NULL OR t.brand_id = sqlc.narg(brand_id)) AND (sqlc.narg(account_id)::uuid IS NULL OR t.social_account_id = sqlc.narg(account_id))
  AND (sqlc.narg(content_kind)::text IS NULL OR p.content_kind = sqlc.narg(content_kind));
