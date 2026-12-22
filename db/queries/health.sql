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

-- An account that works again (checked, or connected anew) gets its pause lifted; the pause job reschedules what it held.
-- name: LiftRecoveredHealthPauses :execrows
UPDATE queue_pauses p SET resume_at = now() FROM social_accounts a
WHERE p.social_account_id = a.id AND p.paused_by_type = 'system' AND p.reason = 'account_health' AND p.resumed_at IS NULL
  AND p.resume_at IS NULL AND a.status = 'active';
