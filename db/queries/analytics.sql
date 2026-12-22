-- Queries owned by internal/analytics (Phase 6). Names are prefixed with Anl. Reporting reads use hand-written SQL in
-- internal/analytics/report.go (aggregations with N/A semantics are clearer in Go than in generated code).

-- name: AnlDuePosts :many
-- Published posts whose next fetch is due, least recently due first, at most per_account of each account so that one
-- busy account cannot fill the whole batch. A platform may not list a post right after publishing, so nothing is asked
-- before until. Accounts that are rate limited for publishing, disabled or waiting for a reconnect are left alone.
SELECT id, workspace_id, brand_id, social_account_id, provider, external_post_id, published_at, brand_timezone,
  external_account_id, instance_url, username, failure_count, last_error_code
FROM (
  SELECT pt.id, pt.workspace_id, pt.brand_id, pt.social_account_id, a.provider, pt.external_post_id, pt.published_at, b.timezone AS brand_timezone,
    a.external_account_id, a.instance_url, a.username, COALESCE(s.failure_count, 0)::int AS failure_count, s.last_error_code,
    COALESCE(s.next_attempt_at, pt.published_at) AS due_at,
    row_number() OVER (PARTITION BY pt.social_account_id ORDER BY COALESCE(s.next_attempt_at, pt.published_at)) AS n
  FROM post_targets pt
  JOIN social_accounts a ON a.id = pt.social_account_id
  JOIN brands b ON b.id = pt.brand_id
  LEFT JOIN analytics_fetch_state s ON s.subject_type = 'post' AND s.subject_id = pt.id
  WHERE pt.status = 'PUBLISHED' AND pt.external_post_id IS NOT NULL AND pt.published_at >= @since::timestamptz
    AND pt.published_at <= @until::timestamptz
    AND a.deleted_at IS NULL AND b.deleted_at IS NULL AND a.status NOT IN ('needs_reconnect', 'disabled')
    AND (a.rate_limited_until IS NULL OR a.rate_limited_until <= @now::timestamptz)
    AND a.provider = ANY(@providers::text[])
    AND (s.subject_id IS NULL OR (NOT s.done AND s.next_attempt_at <= @now::timestamptz))
) due
WHERE n <= @per_account::int
ORDER BY due_at LIMIT @row_limit;

-- name: AnlDueRechecks :many
-- YouTube requires stored statistics to be verified every 30 days: posts past the collection window whose newest
-- snapshot is getting old.
SELECT pt.id, pt.workspace_id, pt.brand_id, pt.social_account_id, a.provider, pt.external_post_id, pt.published_at, b.timezone AS brand_timezone,
  a.external_account_id, a.instance_url, a.username, COALESCE(s.failure_count, 0)::int AS failure_count, s.last_error_code
FROM post_targets pt
JOIN social_accounts a ON a.id = pt.social_account_id
JOIN brands b ON b.id = pt.brand_id
LEFT JOIN analytics_fetch_state s ON s.subject_type = 'post' AND s.subject_id = pt.id
WHERE pt.status = 'PUBLISHED' AND pt.external_post_id IS NOT NULL AND a.provider = 'youtube' AND pt.published_at < @published_before::timestamptz
  AND a.deleted_at IS NULL AND b.deleted_at IS NULL AND a.status NOT IN ('needs_reconnect', 'disabled')
  AND (a.rate_limited_until IS NULL OR a.rate_limited_until <= @now::timestamptz)
  AND (s.subject_id IS NULL OR (NOT s.done AND s.next_attempt_at <= @now::timestamptz))
  AND (SELECT max(v.fetched_at) FROM analytics_snapshots v WHERE v.post_target_id = pt.id) < @verified_before::timestamptz
ORDER BY pt.published_at LIMIT @row_limit;

-- name: AnlAccountAnswered :one
-- Whether the account produced real numbers for something else since a moment.
SELECT (EXISTS (SELECT 1 FROM analytics_snapshots p WHERE p.social_account_id = @social_account_id AND p.post_target_id <> @post_target_id
          AND p.fetched_at >= @since::timestamptz)
  OR EXISTS (SELECT 1 FROM account_analytics_snapshots a WHERE a.social_account_id = @social_account_id AND a.fetched_at >= @since::timestamptz))::boolean AS answered;

-- name: AnlTouchSnapshots :exec
-- A successful answer without numbers still verifies that the post exists.
UPDATE analytics_snapshots s SET fetched_at = @fetched_at WHERE s.post_target_id = @post_target_id
  AND s.metric_date = (SELECT max(m.metric_date) FROM analytics_snapshots m WHERE m.post_target_id = @post_target_id);

-- name: AnlDeleteTargetSnapshots :exec
DELETE FROM analytics_snapshots WHERE post_target_id = $1;

-- name: AnlCleanupDisconnectedPosts :execrows
DELETE FROM analytics_snapshots s USING social_accounts a, brands b
WHERE a.id = s.social_account_id AND b.id = a.brand_id AND (a.deleted_at < @before::timestamptz OR b.deleted_at < @before::timestamptz);

-- name: AnlCleanupDisconnectedAccounts :execrows
DELETE FROM account_analytics_snapshots s USING social_accounts a, brands b
WHERE a.id = s.social_account_id AND b.id = a.brand_id AND (a.deleted_at < @before::timestamptz OR b.deleted_at < @before::timestamptz);

-- name: AnlCleanupGonePosts :execrows
DELETE FROM analytics_snapshots s USING analytics_fetch_state st
WHERE st.subject_type = 'post' AND st.subject_id = s.post_target_id AND st.done AND st.last_error_code = 'post_gone';

-- name: AnlCleanupOldPosts :execrows
DELETE FROM analytics_snapshots s USING social_accounts a
WHERE a.id = s.social_account_id AND s.metric_date < CASE WHEN a.provider = 'linkedin' THEN @linkedin_before::date ELSE @before::date END;

-- name: AnlCleanupOldAccounts :execrows
DELETE FROM account_analytics_snapshots s USING social_accounts a
WHERE a.id = s.social_account_id AND s.metric_date < CASE WHEN a.provider = 'linkedin' THEN @linkedin_before::date ELSE @before::date END;

-- name: AnlCleanupUnverifiedYouTube :execrows
-- Keeps every row of a post that was verified recently; deletes all rows of the others.
DELETE FROM analytics_snapshots s USING social_accounts a
WHERE a.id = s.social_account_id AND a.provider = 'youtube' AND NOT EXISTS (
  SELECT 1 FROM analytics_snapshots v WHERE v.post_target_id = s.post_target_id AND v.fetched_at >= @verified_since::timestamptz);

-- name: AnlCleanupPinterest :execrows
DELETE FROM analytics_snapshots s USING social_accounts a WHERE a.id = s.social_account_id AND a.provider = 'pinterest';

-- name: AnlDueAccounts :many
SELECT a.id, a.workspace_id, a.brand_id, a.provider, a.external_account_id, a.instance_url, a.username, b.timezone AS brand_timezone,
  COALESCE(s.failure_count, 0)::int AS failure_count
FROM social_accounts a
JOIN brands b ON b.id = a.brand_id
LEFT JOIN analytics_fetch_state s ON s.subject_type = 'account' AND s.subject_id = a.id
WHERE a.deleted_at IS NULL AND b.deleted_at IS NULL AND a.status NOT IN ('needs_reconnect', 'disabled')
  AND (a.rate_limited_until IS NULL OR a.rate_limited_until <= @now::timestamptz)
  AND a.provider = ANY(@providers::text[])
  AND (s.subject_id IS NULL OR (NOT s.done AND s.next_attempt_at <= @now::timestamptz))
ORDER BY COALESCE(s.next_attempt_at, a.created_at) LIMIT @row_limit;

-- name: AnlSaveState :exec
INSERT INTO analytics_fetch_state (subject_type, subject_id, social_account_id, last_attempt_at, next_attempt_at, failure_count, last_error_code, done)
VALUES (@subject_type, @subject_id, @social_account_id, @last_attempt_at, @next_attempt_at, @failure_count, sqlc.narg(last_error_code), @done)
ON CONFLICT (subject_type, subject_id) DO UPDATE SET last_attempt_at = EXCLUDED.last_attempt_at, next_attempt_at = EXCLUDED.next_attempt_at,
  failure_count = EXCLUDED.failure_count, last_error_code = EXCLUDED.last_error_code, done = EXCLUDED.done;

-- name: AnlPausedProviders :many
SELECT provider FROM analytics_provider_pauses WHERE paused_until > @now;

-- name: AnlPauseProvider :exec
INSERT INTO analytics_provider_pauses (provider, paused_until, reason) VALUES (@provider, @paused_until, @reason)
ON CONFLICT (provider) DO UPDATE SET paused_until = GREATEST(analytics_provider_pauses.paused_until, EXCLUDED.paused_until), reason = EXCLUDED.reason;

-- name: AnlCallsSince :many
SELECT provider, COALESCE(sum(units), 0)::bigint AS calls FROM api_usage WHERE operation = 'analytics' AND occurred_at >= @since GROUP BY provider;

-- name: AnlUpsertPostSnapshot :exec
-- A value the platform stops reporting later in the day does not erase the one already stored.
INSERT INTO analytics_snapshots (workspace_id, brand_id, post_target_id, social_account_id, metric_date, impressions, reach, views, likes, comments, shares, saves, link_clicks, video_views, watch_time_ms, engagements, fetched_at, is_simulated)
VALUES (@workspace_id, @brand_id, @post_target_id, @social_account_id, @metric_date, sqlc.narg(impressions), sqlc.narg(reach), sqlc.narg(views), sqlc.narg(likes), sqlc.narg(comments), sqlc.narg(shares), sqlc.narg(saves), sqlc.narg(link_clicks), sqlc.narg(video_views), sqlc.narg(watch_time_ms), sqlc.narg(engagements), @fetched_at, @is_simulated)
ON CONFLICT (post_target_id, metric_date) DO UPDATE SET
  impressions = COALESCE(EXCLUDED.impressions, analytics_snapshots.impressions), reach = COALESCE(EXCLUDED.reach, analytics_snapshots.reach), views = COALESCE(EXCLUDED.views, analytics_snapshots.views), likes = COALESCE(EXCLUDED.likes, analytics_snapshots.likes), comments = COALESCE(EXCLUDED.comments, analytics_snapshots.comments), shares = COALESCE(EXCLUDED.shares, analytics_snapshots.shares), saves = COALESCE(EXCLUDED.saves, analytics_snapshots.saves), link_clicks = COALESCE(EXCLUDED.link_clicks, analytics_snapshots.link_clicks), video_views = COALESCE(EXCLUDED.video_views, analytics_snapshots.video_views), watch_time_ms = COALESCE(EXCLUDED.watch_time_ms, analytics_snapshots.watch_time_ms), engagements = COALESCE(EXCLUDED.engagements, analytics_snapshots.engagements),
  fetched_at = EXCLUDED.fetched_at, is_simulated = EXCLUDED.is_simulated;

-- name: AnlPreviousFollowers :one
SELECT followers FROM account_analytics_snapshots
WHERE social_account_id = @social_account_id AND metric_date < @metric_date AND followers IS NOT NULL AND is_simulated = @is_simulated
ORDER BY metric_date DESC LIMIT 1;

-- name: AnlUpsertAccountSnapshot :exec
INSERT INTO account_analytics_snapshots (workspace_id, brand_id, social_account_id, metric_date, followers, follower_delta, reach, impressions,
  profile_views, fetched_at, is_simulated)
VALUES (@workspace_id, @brand_id, @social_account_id, @metric_date, sqlc.narg(followers), sqlc.narg(follower_delta), sqlc.narg(reach),
  sqlc.narg(impressions), sqlc.narg(profile_views), @fetched_at, @is_simulated)
ON CONFLICT (social_account_id, metric_date) DO UPDATE SET followers = COALESCE(EXCLUDED.followers, account_analytics_snapshots.followers),
  follower_delta = COALESCE(EXCLUDED.follower_delta, account_analytics_snapshots.follower_delta),
  reach = COALESCE(EXCLUDED.reach, account_analytics_snapshots.reach),
  impressions = COALESCE(EXCLUDED.impressions, account_analytics_snapshots.impressions),
  profile_views = COALESCE(EXCLUDED.profile_views, account_analytics_snapshots.profile_views),
  fetched_at = EXCLUDED.fetched_at, is_simulated = EXCLUDED.is_simulated;

-- name: AnlInsertAPIUsage :exec
INSERT INTO api_usage (workspace_id, brand_id, social_account_id, provider, operation, units, cost_usd_micros, publishing_attempt_id, http_status, occurred_at)
VALUES (@workspace_id, sqlc.narg(brand_id), sqlc.narg(social_account_id), @provider, @operation, @units, sqlc.narg(cost_usd_micros),
  sqlc.narg(publishing_attempt_id), sqlc.narg(http_status), @occurred_at);
