-- Actions on many posts, and deleting published ones.

-- name: BulkArticlePosts :many
-- Posts of an article that still have something to stop.
SELECT p.id, p.brand_id, p.title, p.status, max(v.caption)::text AS caption,
  count(*) FILTER (WHERE t.status IN ('DRAFT', 'PENDING_REVIEW', 'APPROVED', 'SCHEDULED', 'QUEUED', 'PAUSED'))::int AS open_targets,
  count(*) FILTER (WHERE t.status IN ('SCHEDULED', 'QUEUED', 'PAUSED'))::int AS scheduled_targets
FROM posts p JOIN post_targets t ON t.post_id = p.id AND t.post_version_id = p.current_version_id
JOIN post_versions v ON v.id = p.current_version_id
WHERE p.workspace_id = @workspace_id AND p.article_id = @article_id AND p.deleted_at IS NULL
GROUP BY p.id
HAVING count(*) FILTER (WHERE t.status IN ('SCHEDULED', 'QUEUED', 'PAUSED')) > 0
ORDER BY p.created_at;

-- name: BulkArticle :one
SELECT id, brand_id, title FROM articles WHERE workspace_id = @workspace_id AND id = @id;

-- name: TargetMarkRemoved :execrows
UPDATE post_targets SET removed_at = now() WHERE id = @id AND status = 'PUBLISHED' AND removed_at IS NULL;

-- A person says the post was deleted on the platform by hand; nothing is asked there.
-- name: TargetMarkRemovedByHand :execrows
UPDATE post_targets SET removed_at = now(), removed_by = @removed_by, removed_by_hand = true
WHERE id = @id AND status = 'PUBLISHED' AND removed_at IS NULL;
