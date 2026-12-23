-- name: CreatePublishingJob :one
INSERT INTO publishing_jobs (trace_parent, workspace_id, brand_id, post_target_id, social_account_id, kind, status, run_at, priority, max_attempts, provider_idempotency_key, created_by_type, created_by_user_id)
VALUES (sqlc.narg(trace_parent), @workspace_id, @brand_id, @post_target_id, @social_account_id, @kind, 'queued', @run_at, @priority, @max_attempts, @provider_idempotency_key, @created_by_type, sqlc.narg(created_by_user_id))
ON CONFLICT (post_target_id, kind) WHERE status NOT IN ('succeeded', 'failed', 'dead', 'cancelled') DO UPDATE SET run_at = EXCLUDED.run_at, priority = EXCLUDED.priority, trace_parent = EXCLUDED.trace_parent
RETURNING *;

-- name: GetPublishingJob :one
SELECT * FROM publishing_jobs WHERE id = $1;

-- name: GetPublishingJobForUpdate :one
SELECT * FROM publishing_jobs WHERE id = $1 FOR UPDATE;

-- ClaimDueJobs hands due jobs to this dispatcher. SKIP LOCKED makes concurrent schedulers safe; the lease lets a
-- crashed worker's job be recovered by RecoverStaleJobs. An account publishes one post at a time, so only one job of
-- each account is handed out: the one planned first. Handing out all of them would make them collide and wait, and the
-- order would be left to chance. Held posts come last, so one whose pause ended without giving it a new time also
-- waits behind every due post of its account.
-- name: ClaimDueJobs :many
UPDATE publishing_jobs SET status = 'dispatched', dispatched_at = now(), locked_by = @locked_by, locked_until = now() + make_interval(secs => @lease_seconds::float8)
WHERE id IN (
  SELECT j.id FROM publishing_jobs j
  WHERE j.status IN ('queued', 'retry_wait') AND j.run_at <= now() AND j.id IN (
    SELECT DISTINCT ON (d.social_account_id) d.id
    FROM publishing_jobs d JOIN post_targets t ON t.id = d.post_target_id
    WHERE d.status IN ('queued', 'retry_wait') AND d.run_at <= now()
      AND NOT EXISTS (SELECT 1 FROM publishing_jobs o WHERE o.social_account_id = d.social_account_id AND o.status IN ('dispatched', 'running'))
    -- A held post only looks again at its pause: it must not take the turn of one that can go out. With hundreds of
    -- held posts of one kind it otherwise would, again and again.
    ORDER BY d.social_account_id, (t.status = 'PAUSED'), d.priority DESC, COALESCE(t.scheduled_at, d.run_at), d.created_at, d.id)
  ORDER BY j.priority DESC, j.run_at LIMIT @row_limit FOR UPDATE OF j SKIP LOCKED)
RETURNING *;

-- name: StartJob :one
UPDATE publishing_jobs SET status = 'running', started_at = now(), attempt_count = attempt_count + 1, prepare_failures = 0, locked_by = @locked_by,
  locked_until = now() + make_interval(secs => @lease_seconds::float8), fencing_token = @fencing_token
WHERE id = @id AND status IN ('dispatched', 'queued', 'retry_wait', 'reconciling') RETURNING *;

-- name: FinishJob :exec
UPDATE publishing_jobs SET status = @status, finished_at = CASE WHEN @status IN ('succeeded', 'failed', 'dead', 'cancelled') THEN now() ELSE finished_at END,
  locked_by = NULL, locked_until = NULL, run_at = COALESCE(sqlc.narg(run_at), run_at),
  last_error_kind = sqlc.narg(last_error_kind), last_error_code = sqlc.narg(last_error_code), last_error_message = sqlc.narg(last_error_message)
WHERE id = @id;

-- name: RequeueJob :exec
UPDATE publishing_jobs SET status = 'queued', run_at = @run_at, locked_by = NULL, locked_until = NULL WHERE id = @id;

-- RecoverStaleJobs returns jobs whose worker lease expired (worker crash, restart, lost Redis task). Running jobs become
-- 'reconciling' because the provider call may already have happened.
-- name: RecoverStaleJobs :many
UPDATE publishing_jobs SET status = CASE WHEN status = 'running' THEN 'reconciling' ELSE 'queued' END, locked_by = NULL, locked_until = NULL, run_at = now()
WHERE status IN ('dispatched', 'running', 'reconciling') AND locked_until < now()
RETURNING id, status;

-- name: ClaimReconcilingJobs :many
UPDATE publishing_jobs SET status = 'dispatched', locked_by = @locked_by, locked_until = now() + make_interval(secs => @lease_seconds::float8)
WHERE id IN (SELECT id FROM publishing_jobs WHERE status = 'reconciling' AND locked_until IS NULL ORDER BY run_at LIMIT @row_limit FOR UPDATE SKIP LOCKED)
RETURNING *;

-- name: CancelOpenJobsForTargets :execrows
UPDATE publishing_jobs SET status = 'cancelled', finished_at = now(), locked_by = NULL, locked_until = NULL
WHERE post_target_id = ANY(@target_ids::uuid[]) AND status IN ('queued', 'retry_wait', 'dispatched');

-- name: ListJobsForTarget :many
SELECT * FROM publishing_jobs WHERE post_target_id = $1 ORDER BY created_at DESC;

-- name: ListDeadJobs :many
SELECT j.*, t.post_id FROM publishing_jobs j JOIN post_targets t ON t.id = j.post_target_id
WHERE j.workspace_id = @workspace_id AND j.status IN ('dead', 'failed') AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR j.brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
ORDER BY j.finished_at DESC NULLS LAST LIMIT 100;

-- name: CreateAttempt :one
INSERT INTO publishing_attempts (workspace_id, publishing_job_id, attempt_no, idempotency_key, worker_id, fencing_token, request_hash, provider_state)
VALUES (@workspace_id, @publishing_job_id, @attempt_no, @idempotency_key, @worker_id, @fencing_token, @request_hash, @provider_state) RETURNING *;

-- name: CheckpointAttempt :execrows
UPDATE publishing_attempts SET provider_state = @provider_state WHERE id = @id AND outcome = 'in_flight';

-- name: FinishAttempt :exec
UPDATE publishing_attempts SET outcome = @outcome, http_status = sqlc.narg(http_status), error_code = sqlc.narg(error_code), error_message = sqlc.narg(error_message),
  retry_after_seconds = sqlc.narg(retry_after_seconds), external_post_id = sqlc.narg(external_post_id), external_url = sqlc.narg(external_url), finished_at = now()
WHERE id = @id;

-- name: LatestAttempt :one
SELECT * FROM publishing_attempts WHERE publishing_job_id = $1 ORDER BY attempt_no DESC LIMIT 1;

-- name: ListAttemptsForTarget :many
SELECT a.* FROM publishing_attempts a JOIN publishing_jobs j ON j.id = a.publishing_job_id WHERE j.post_target_id = $1 ORDER BY a.started_at DESC LIMIT 50;

-- name: LatestProviderState :one
SELECT a.provider_state FROM publishing_attempts a JOIN publishing_jobs j ON j.id = a.publishing_job_id
WHERE j.post_target_id = @post_target_id AND j.kind = 'publish' AND a.provider_state <> '{}'::jsonb ORDER BY a.started_at DESC, a.id DESC LIMIT 1;

-- name: InsertPublishingLog :exec
INSERT INTO publishing_logs (workspace_id, publishing_job_id, publishing_attempt_id, level, step, message, data)
VALUES (@workspace_id, @publishing_job_id, sqlc.narg(publishing_attempt_id), @level, @step, @message, @data);

-- name: ListPublishingLogsForTarget :many
SELECT l.* FROM publishing_logs l JOIN publishing_jobs j ON j.id = l.publishing_job_id WHERE j.post_target_id = $1 ORDER BY l.created_at DESC LIMIT 200;

-- name: DeletePublishingLogsBefore :execrows
DELETE FROM publishing_logs WHERE created_at < $1;

-- ReopenJob puts a finished job of a target back in the queue (manual retry / reschedule after cancel). It keeps the
-- provider idempotency key (unique per account), so providers that dedupe never see a second post. The attempt budget restarts.
-- name: ReopenJob :one
UPDATE publishing_jobs SET status = 'queued', run_at = @run_at, attempt_count = 0, prepare_failures = 0, finished_at = NULL, started_at = NULL, dispatched_at = NULL,
  locked_by = NULL, locked_until = NULL, last_error_kind = NULL, last_error_code = NULL, last_error_message = NULL, trace_parent = sqlc.narg(trace_parent)
WHERE id = @id AND status IN ('succeeded', 'failed', 'dead', 'cancelled') RETURNING *;

-- ListTargetsInPauseScope lists current-version targets of a workspace (optionally one brand/account) in the given
-- statuses; the engine moves them to PAUSED on pause and back on resume.
-- name: ListTargetsInPauseScope :many
SELECT t.*, p.content_kind AS post_content_kind FROM post_targets t JOIN posts p ON p.id = t.post_id
WHERE t.workspace_id = @workspace_id AND p.deleted_at IS NULL AND p.current_version_id = t.post_version_id
  AND (sqlc.narg(brand_id)::uuid IS NULL OR t.brand_id = sqlc.narg(brand_id)::uuid)
  AND (sqlc.narg(social_account_id)::uuid IS NULL OR t.social_account_id = sqlc.narg(social_account_id)::uuid)
  AND t.status = ANY(@statuses::text[])
ORDER BY t.scheduled_at NULLS LAST LIMIT 5000;

-- StartReconcile takes a job whose previous attempt may have reached the provider (in_flight/unknown). It does not
-- count as a new attempt: the worker only asks the provider whether the post exists.
-- name: StartReconcile :one
UPDATE publishing_jobs SET status = 'reconciling', started_at = now(), prepare_failures = 0, locked_by = @locked_by,
  locked_until = now() + make_interval(secs => @lease_seconds::float8), fencing_token = @fencing_token
WHERE id = @id AND status IN ('dispatched', 'queued', 'retry_wait', 'reconciling') RETURNING *;

-- MarkJobReconciling records an UNKNOWN outcome while the worker keeps its lease and reconciles in the same run.
-- name: MarkJobReconciling :exec
UPDATE publishing_jobs SET status = 'reconciling', last_error_kind = 'unknown', last_error_code = sqlc.narg(last_error_code),
  last_error_message = sqlc.narg(last_error_message)
WHERE id = @id;

-- RenewJobLease extends the lease of a job this worker still owns (heartbeat during long provider calls).
-- name: RenewJobLease :execrows
UPDATE publishing_jobs SET locked_until = now() + make_interval(secs => @lease_seconds::float8)
WHERE id = @id AND locked_by = @locked_by AND fencing_token = @fencing_token AND status IN ('running', 'reconciling');

-- name: SetJobAnswerLost :exec
UPDATE publishing_jobs SET answer_lost = @answer_lost WHERE id = @id;

-- name: ClearTargetAnswerLost :exec
UPDATE publishing_jobs SET answer_lost = false WHERE post_target_id = $1;

-- name: TargetAnswerLost :one
SELECT EXISTS (SELECT 1 FROM publishing_jobs WHERE post_target_id = $1 AND answer_lost);

-- DeferUnpreparedJob puts a job that failed before it started back with a delay that doubles, up to an hour.
-- name: DeferUnpreparedJob :one
UPDATE publishing_jobs SET prepare_failures = prepare_failures + 1, status = 'retry_wait', locked_by = NULL, locked_until = NULL,
  run_at = now() + make_interval(secs => LEAST(3600, 30 * power(2, LEAST(prepare_failures, 10)))::float8)
WHERE id = @id AND status IN ('dispatched', 'queued', 'retry_wait', 'reconciling')
  -- Not a job another worker is checking at this moment.
  AND NOT (status = 'reconciling' AND locked_until IS NOT NULL AND locked_until > now())
RETURNING prepare_failures;

-- RequeueDispatchedJobs takes back jobs that were handed to a queue which no longer holds them.
-- name: RequeueDispatchedJobs :execrows
UPDATE publishing_jobs SET status = 'queued', run_at = now(), locked_by = NULL, locked_until = NULL WHERE status = 'dispatched';
