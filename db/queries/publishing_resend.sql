-- name: MarkHumanResend :exec
-- A person chose to send the target again: bind that permission to the exact "request sent" marker they are
-- overriding (no clocks are compared), so an adapter may repeat that one request and no later one. Selects the same
-- row as LatestProviderState.
UPDATE publishing_attempts SET provider_state = jsonb_set(provider_state, '{resend_for}', provider_state -> 'create_sent_at')
WHERE id = (SELECT a.id FROM publishing_attempts a JOIN publishing_jobs j ON j.id = a.publishing_job_id
            WHERE j.post_target_id = @post_target_id AND j.kind = 'publish' AND a.provider_state <> '{}'::jsonb
            ORDER BY a.started_at DESC, a.id DESC LIMIT 1)
  AND provider_state ? 'create_sent_at';
