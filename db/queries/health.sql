-- Periodic account health check (FR-SOC-017).

-- New accounts get a time within the next day, so that checks are spread out.
-- name: PlanNewHealthChecks :execrows
UPDATE social_accounts SET next_health_check_at = sqlc.arg(at_time)::timestamptz + random() * interval '24 hours'
WHERE next_health_check_at IS NULL AND deleted_at IS NULL;

-- At most per_provider accounts of one platform per run. The next check is set before the platform is called, so that a
-- crash costs one check and never repeats it.
-- name: ClaimDueHealthChecks :many
UPDATE social_accounts SET next_health_check_at = sqlc.arg(at_time)::timestamptz + interval '24 hours'
WHERE social_accounts.id IN (
  SELECT d.id FROM (
    SELECT a.id, row_number() OVER (PARTITION BY a.provider ORDER BY a.next_health_check_at, a.id) AS n
    FROM social_accounts a
    WHERE a.deleted_at IS NULL AND a.status IN ('active', 'error', 'rate_limited') AND a.next_health_check_at <= sqlc.arg(at_time)::timestamptz
      AND (a.rate_limited_until IS NULL OR a.rate_limited_until <= sqlc.arg(at_time)::timestamptz) AND a.provider <> ALL(@excluded::text[])
  ) d WHERE d.n <= @per_provider::int
)
RETURNING social_accounts.id;

-- name: HasHealthPause :one
SELECT EXISTS (SELECT 1 FROM queue_pauses WHERE social_account_id = @social_account_id::uuid AND paused_by_type = 'system'
  AND reason = 'account_health' AND resumed_at IS NULL AND resume_at IS NULL);

-- An account that works again (checked, or connected anew) ends its pause; the caller reschedules what it held in the
-- same transaction, so no held post goes out before the posting rules were applied again. One pause per transaction.
-- name: ListRecoveredHealthPauses :many
SELECT p.id FROM queue_pauses p JOIN social_accounts a ON a.id = p.social_account_id
WHERE p.paused_by_type = 'system' AND p.reason = 'account_health' AND p.resumed_at IS NULL AND a.status = 'active' AND a.deleted_at IS NULL
ORDER BY p.paused_at;

-- name: EndRecoveredHealthPause :one
UPDATE queue_pauses p SET resumed_at = now() FROM social_accounts a
WHERE p.id = @id AND p.social_account_id = a.id AND p.resumed_at IS NULL AND a.status = 'active' AND a.deleted_at IS NULL
RETURNING p.*;

-- name: CloseHealthPauses :exec
UPDATE queue_pauses SET resumed_at = now() WHERE social_account_id = @social_account_id::uuid AND paused_by_type = 'system'
  AND reason = 'account_health' AND resumed_at IS NULL;

-- name: LockSocialAccount :one
SELECT * FROM social_accounts WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: RecordHealthFailure :one
UPDATE social_accounts SET health_failures = LEAST(health_failures + 1, 100), health_failed_at = sqlc.arg(at_time)::timestamptz,
  next_health_check_at = sqlc.arg(retry_at)::timestamptz
WHERE id = @id RETURNING health_failures;

-- name: ClearHealthFailures :exec
UPDATE social_accounts SET health_failures = 0, health_failed_at = NULL WHERE id = @id;

-- How one platform does right now: accounts that failed and accounts that worked since the given time.
-- name: HealthOfProvider :one
SELECT count(*) FILTER (WHERE health_failed_at >= sqlc.arg(since)::timestamptz) AS failing,
  count(*) FILTER (WHERE health_failed_at IS NULL AND status = 'active' AND last_validated_at >= sqlc.arg(since)::timestamptz) AS working
FROM social_accounts WHERE provider = @provider AND deleted_at IS NULL;

-- After a first refusal a few other accounts of the platform are asked soon, so that the second answer can be told
-- apart from a fault of the platform.
-- name: AskOtherAccountsSoon :execrows
UPDATE social_accounts SET next_health_check_at = sqlc.arg(at_time)::timestamptz
WHERE social_accounts.id IN (
  SELECT a.id FROM social_accounts a
  WHERE a.provider = @provider AND a.id <> @id AND a.deleted_at IS NULL AND a.status = 'active'
    AND (a.rate_limited_until IS NULL OR a.rate_limited_until <= sqlc.arg(at_time)::timestamptz)
    AND (a.health_failed_at IS NULL OR a.health_failed_at < sqlc.arg(since)::timestamptz)
    AND (a.last_validated_at IS NULL OR a.last_validated_at < sqlc.arg(since)::timestamptz)
  ORDER BY a.next_health_check_at NULLS FIRST, a.id LIMIT 5
);
