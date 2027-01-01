-- name: MarkHumanResend :exec
-- A person chose to send the target again: bind that permission to the exact "request sent" marker they are
-- overriding (no clocks are compared), so an adapter may repeat that one request and no later one. Selects the same
-- row as LatestProviderState.
UPDATE publishing_attempts SET provider_state = jsonb_set(provider_state, '{resend_for}', provider_state -> 'create_sent_at')
WHERE id = (SELECT a.id FROM publishing_attempts a JOIN publishing_jobs j ON j.id = a.publishing_job_id
            WHERE j.post_target_id = @post_target_id AND j.kind = 'publish' AND a.provider_state <> '{}'::jsonb
            ORDER BY a.started_at DESC, a.id DESC LIMIT 1)
  AND provider_state ? 'create_sent_at';

-- name: PostClaimedByAnotherTarget :one
-- Another target holds this post id. For a post recognised only by its content (searched): any target of the workspace
-- holds it, or another one ever sent the very same request (it may have made this post, also after a resend).
SELECT (EXISTS (
  SELECT 1 FROM post_targets t
  WHERE t.workspace_id = @workspace_id AND t.id <> @target_id AND t.external_post_id = @external_post_id::text
    AND (t.social_account_id = @social_account_id OR @searched::boolean)
) OR (@searched::boolean AND EXISTS (
  SELECT 1 FROM publishing_attempts a
  JOIN publishing_jobs j ON j.id = a.publishing_job_id
  WHERE a.workspace_id = @workspace_id AND j.post_target_id <> @target_id
    AND a.provider_state ->> 'search_key' = @search_key::text AND a.provider_state ? 'create_sent_at'
)))::boolean;

-- name: AttemptAddTakenPost :exec
UPDATE publishing_attempts SET provider_state = jsonb_set(provider_state, '{taken_posts}',
  COALESCE(provider_state -> 'taken_posts', '[]'::jsonb) || to_jsonb(@post_id::text))
WHERE id = @id;
