-- Plans, usage and limits (internal/plans).

-- name: PlanUpsert :one
INSERT INTO plans (code, name, limits, features, price_id) VALUES (@code, @name, @limits, @features, sqlc.narg(price_id))
ON CONFLICT (code) DO UPDATE SET name = excluded.name, limits = excluded.limits, features = excluded.features, price_id = excluded.price_id, archived_at = NULL
RETURNING *;

-- name: PlanGet :one
SELECT * FROM plans WHERE code = @code;

-- name: PlanList :many
SELECT * FROM plans ORDER BY archived_at NULLS FIRST, code;

-- name: PlanArchive :execrows
UPDATE plans SET archived_at = now() WHERE code = @code AND archived_at IS NULL;

-- name: PlanOverrideGet :one
SELECT plan_code, bulk FROM workspace_plan_overrides WHERE workspace_id = @workspace_id;

-- name: PlanOverrideSet :exec
INSERT INTO workspace_plan_overrides (workspace_id, plan_code) VALUES (@workspace_id, @plan_code)
ON CONFLICT (workspace_id) DO UPDATE SET plan_code = excluded.plan_code, set_at = now(), bulk = false;

-- name: PlanOverrideDelete :execrows
DELETE FROM workspace_plan_overrides WHERE workspace_id = @workspace_id;

-- name: PlanSubscriptionGet :one
SELECT * FROM workspace_subscriptions WHERE workspace_id = @workspace_id;

-- name: PlanAssignUnassigned :execrows
INSERT INTO workspace_plan_overrides (workspace_id, plan_code, bulk)
SELECT w.id, @plan_code, true FROM workspaces w WHERE w.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM workspace_plan_overrides o WHERE o.workspace_id = w.id)
  AND NOT EXISTS (SELECT 1 FROM workspace_subscriptions s WHERE s.workspace_id = w.id AND s.subscription_id IS NOT NULL);

-- name: PlanWorkspaces :many
SELECT w.id, w.name, w.slug, w.created_at, o.plan_code AS override_code, s.plan_code AS subscription_code, s.status AS subscription_status
FROM workspaces w
LEFT JOIN workspace_plan_overrides o ON o.workspace_id = w.id
LEFT JOIN workspace_subscriptions s ON s.workspace_id = w.id
WHERE w.deleted_at IS NULL AND (sqlc.narg(search)::text IS NULL OR w.name ILIKE '%' || sqlc.narg(search)::text || '%' OR w.slug ILIKE '%' || sqlc.narg(search)::text || '%')
ORDER BY w.created_at DESC LIMIT @row_limit;

-- name: PlanWorkspaceBySlug :one
SELECT id FROM workspaces WHERE slug = @slug AND deleted_at IS NULL;

-- name: PlanLock :exec
SELECT pg_advisory_xact_lock(hashtextextended(@key::text, 771));

-- name: PlanCountBrands :one
SELECT count(*) FROM brands WHERE workspace_id = @workspace_id AND deleted_at IS NULL;

-- name: PlanCountAccounts :one
SELECT count(*) FROM social_accounts a JOIN brands b ON b.id = a.brand_id WHERE a.workspace_id = @workspace_id AND a.deleted_at IS NULL AND b.deleted_at IS NULL;

-- name: PlanCountMembers :one
SELECT (SELECT count(*) FROM workspace_members m WHERE m.workspace_id = @workspace_id AND m.status = 'active')
  + (SELECT count(*) FROM invitations i WHERE i.workspace_id = @workspace_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now());

-- name: PlanStorageBytes :one
-- Every object that has not been removed counts: the file and the upload it was converted from. Uploads that were
-- started and left count for one day.
SELECT COALESCE(sum(size_bytes + COALESCE((metadata -> 'original' ->> 'size_bytes')::bigint, 0)), 0)::bigint FROM media_assets
WHERE workspace_id = @workspace_id AND purged_at IS NULL
  AND NOT (status = 'uploading' AND created_at < now() - interval '24 hours');

-- name: PlanAIMicros :one
SELECT COALESCE(sum(cost_usd_micros), 0)::bigint FROM ai_usage
WHERE workspace_id = @workspace_id AND created_at >= @month_start AND status IN ('reserved', 'succeeded', 'failed');

-- name: PlanScheduledByMonth :many
-- Places per calendar month (UTC) of their publishing time: destinations that are planned or were published. A failed,
-- cancelled or expired one holds no place, with one exception: a post edited after scheduling keeps its place (per
-- post and account) until it is scheduled again, or editing would free the month for other posts. It loses it when the
-- post is deleted, cancelled or published. Only the latest scheduled destination of a pair can still hold a place:
-- once the pair was scheduled again, on a later version or live, the older one is given up. "own" are the places the
-- slots being written already have: the targets about to move, and those of the same posts still held for them after
-- what they say changed (an edit, the source article, the deadline).
SELECT date_trunc('month', x.scheduled_at AT TIME ZONE 'UTC')::date AS month,
  (count(*) FILTER (WHERE x.live AND x.id <> ALL(@moving::uuid[]))
    + count(DISTINCT (x.post_id, x.social_account_id)) FILTER (WHERE x.kept AND x.post_id <> ALL(@posts::uuid[])))::bigint AS others,
  count(DISTINCT (x.post_id, x.social_account_id)) FILTER (WHERE (x.live AND x.id = ANY(@moving::uuid[]))
    OR (x.post_id = ANY(@posts::uuid[]) AND (x.kept
      OR (x.status = 'CANCELLED' AND x.status_reason_code IN ('source_changed', 'deadline_changed', 'awaiting_verification') AND NOT x.superseded)))) AS own
FROM (
  SELECT t.id, t.post_id, t.social_account_id, t.scheduled_at, t.status, t.status_reason_code,
    t.status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PAUSED', 'UNKNOWN', 'PUBLISHED') AS live,
    COALESCE(t.status = 'CANCELLED' AND t.status_reason_code = 'content_edited'
      AND EXISTS (SELECT 1 FROM posts p WHERE p.id = t.post_id AND p.deleted_at IS NULL AND p.status NOT IN ('CANCELLED', 'PUBLISHED'))
      AND NOT s.superseded, false)::boolean AS kept, s.superseded
  FROM post_targets t
    JOIN post_versions v ON v.id = t.post_version_id,
    LATERAL (SELECT EXISTS (SELECT 1 FROM post_targets l JOIN post_versions lv ON lv.id = l.post_version_id
      WHERE l.post_id = t.post_id AND l.social_account_id = t.social_account_id AND l.id <> t.id
        AND (l.status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PAUSED', 'UNKNOWN', 'PUBLISHED')
          OR (lv.version_no > v.version_no AND l.scheduled_at IS NOT NULL)))::boolean AS superseded) s
  WHERE t.workspace_id = @workspace_id AND t.scheduled_at >= @from_time AND t.scheduled_at < @to_time
) x
GROUP BY 1;

-- name: PlanCountCall :one
INSERT INTO plan_api_calls (workspace_id, month, calls) VALUES (@workspace_id, @month, 1)
ON CONFLICT (workspace_id, month) DO UPDATE SET calls = plan_api_calls.calls + 1 RETURNING calls;

-- name: PlanCalls :one
SELECT COALESCE((SELECT calls FROM plan_api_calls WHERE workspace_id = @workspace_id AND month = @month), 0)::bigint;

-- name: PlanNotice :execrows
INSERT INTO plan_notices (workspace_id, limit_key, month) VALUES (@workspace_id, @limit_key, @month) ON CONFLICT DO NOTHING;

-- name: PlanOwnedWorkspaces :many
-- Workspaces the user owns, to count the ones nobody pays or vouches for.
SELECT w.id FROM workspaces w JOIN workspace_members m ON m.workspace_id = w.id JOIN roles r ON r.id = m.role_id
WHERE m.user_id = @user_id AND m.status = 'active' AND r.key = 'owner' AND r.workspace_id IS NULL AND w.deleted_at IS NULL;
