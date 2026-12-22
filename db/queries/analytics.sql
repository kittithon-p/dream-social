-- Queries owned by internal/analytics (Phase 6). Names are prefixed with Anl. Reporting reads use hand-written SQL in
-- internal/analytics/report.go (aggregations with N/A semantics are clearer in Go than in generated code).

-- name: AnlListCollectTargets :many
SELECT pt.id, pt.workspace_id, pt.brand_id, pt.social_account_id, pt.provider, pt.external_post_id, pt.external_url, pt.published_at,
  b.timezone AS brand_timezone
FROM post_targets pt JOIN brands b ON b.id = pt.brand_id
WHERE pt.status = 'PUBLISHED' AND pt.external_post_id IS NOT NULL AND pt.published_at >= @since
ORDER BY pt.published_at DESC LIMIT @row_limit;

-- name: AnlUpsertPostSnapshot :exec
INSERT INTO analytics_snapshots (workspace_id, brand_id, post_target_id, social_account_id, metric_date, impressions, reach, views, likes, comments,
  shares, saves, link_clicks, video_views, watch_time_ms, engagements, raw, fetched_at, is_simulated)
VALUES (@workspace_id, @brand_id, @post_target_id, @social_account_id, @metric_date, sqlc.narg(impressions), sqlc.narg(reach), sqlc.narg(views),
  sqlc.narg(likes), sqlc.narg(comments), sqlc.narg(shares), sqlc.narg(saves), sqlc.narg(link_clicks), sqlc.narg(video_views), sqlc.narg(watch_time_ms),
  sqlc.narg(engagements), @raw, now(), @is_simulated)
ON CONFLICT (post_target_id, metric_date) DO UPDATE SET impressions = EXCLUDED.impressions, reach = EXCLUDED.reach, views = EXCLUDED.views,
  likes = EXCLUDED.likes, comments = EXCLUDED.comments, shares = EXCLUDED.shares, saves = EXCLUDED.saves, link_clicks = EXCLUDED.link_clicks,
  video_views = EXCLUDED.video_views, watch_time_ms = EXCLUDED.watch_time_ms, engagements = EXCLUDED.engagements, raw = EXCLUDED.raw,
  fetched_at = now(), is_simulated = EXCLUDED.is_simulated;

-- name: AnlListCollectAccounts :many
SELECT a.id, a.workspace_id, a.brand_id, a.provider, b.timezone AS brand_timezone
FROM social_accounts a JOIN brands b ON b.id = a.brand_id
WHERE a.deleted_at IS NULL AND a.status = 'active' AND b.deleted_at IS NULL
ORDER BY a.id LIMIT @row_limit;

-- name: AnlPreviousFollowers :one
SELECT followers FROM account_analytics_snapshots
WHERE social_account_id = @social_account_id AND metric_date < @metric_date AND followers IS NOT NULL
ORDER BY metric_date DESC LIMIT 1;

-- name: AnlUpsertAccountSnapshot :exec
INSERT INTO account_analytics_snapshots (workspace_id, brand_id, social_account_id, metric_date, followers, follower_delta, reach, impressions,
  profile_views, raw, fetched_at, is_simulated)
VALUES (@workspace_id, @brand_id, @social_account_id, @metric_date, sqlc.narg(followers), sqlc.narg(follower_delta), sqlc.narg(reach),
  sqlc.narg(impressions), sqlc.narg(profile_views), @raw, now(), @is_simulated)
ON CONFLICT (social_account_id, metric_date) DO UPDATE SET followers = EXCLUDED.followers, follower_delta = EXCLUDED.follower_delta,
  reach = EXCLUDED.reach, impressions = EXCLUDED.impressions, profile_views = EXCLUDED.profile_views, raw = EXCLUDED.raw, fetched_at = now(),
  is_simulated = EXCLUDED.is_simulated;

-- name: AnlInsertAPIUsage :exec
INSERT INTO api_usage (workspace_id, brand_id, social_account_id, provider, operation, units, cost_usd_micros, publishing_attempt_id, http_status, occurred_at)
VALUES (@workspace_id, sqlc.narg(brand_id), sqlc.narg(social_account_id), @provider, @operation, @units, sqlc.narg(cost_usd_micros),
  sqlc.narg(publishing_attempt_id), sqlc.narg(http_status), @occurred_at);
