-- name: ListPostSummaries :many
-- What a list row shows beyond the post itself: the start of the current caption and where the post goes.
SELECT p.id AS post_id, left(v.caption, 200)::text AS caption,
  COALESCE(array_agg(DISTINCT t.provider) FILTER (WHERE t.provider IS NOT NULL), '{}')::text[] AS providers
FROM posts p
JOIN post_versions v ON v.id = p.current_version_id
LEFT JOIN post_targets t ON t.post_version_id = v.id
WHERE p.workspace_id = @workspace_id AND p.id = ANY(@post_ids::uuid[])
GROUP BY p.id, v.caption;
