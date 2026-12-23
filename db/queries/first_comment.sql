-- The first comment we added under a post, so that it can be removed with it (internal/publishing/comment.go).

-- name: AttemptSetFirstComment :exec
UPDATE publishing_attempts SET provider_state = provider_state || jsonb_build_object('first_comment_id', @comment_id::text) WHERE id = @id;

-- name: TargetFirstComment :one
-- The id of the comment when one of the attempts recorded it, and whether the post was to have one at all.
SELECT COALESCE((SELECT a.provider_state ->> 'first_comment_id' FROM publishing_attempts a JOIN publishing_jobs j ON j.id = a.publishing_job_id
    WHERE j.post_target_id = t.id AND j.kind = 'publish' AND a.provider_state ? 'first_comment_id' ORDER BY a.started_at DESC, a.id DESC LIMIT 1), '')::text AS comment_id,
  (COALESCE(t.first_comment_override, v.first_comment, '') <> '' AND t.content_format <> 'story')::bool AS wanted
FROM post_targets t JOIN post_versions v ON v.id = t.post_version_id WHERE t.id = @target_id;
