-- Notification preferences and the daily digest (internal/notify).

-- name: PrefGet :one
SELECT in_app, email FROM notification_preferences WHERE workspace_id = @workspace_id AND user_id = @user_id AND kind = @kind;

-- name: PrefList :many
SELECT kind, in_app, email FROM notification_preferences WHERE workspace_id = @workspace_id AND user_id = @user_id;

-- name: PrefSet :exec
INSERT INTO notification_preferences (workspace_id, user_id, kind, in_app, email) VALUES (@workspace_id, @user_id, @kind, @in_app, @email)
ON CONFLICT (workspace_id, user_id, kind) DO UPDATE SET in_app = EXCLUDED.in_app, email = EXCLUDED.email;

-- name: NotificationSetKind :exec
UPDATE notifications SET kind = @kind, channels = @channels::text[] WHERE id = @id;

-- name: NotificationPage :many
SELECT n.* FROM notifications n WHERE n.workspace_id = @workspace_id AND n.user_id = @user_id AND 'in_app' = ANY(n.channels)
  AND (NOT @unread_only::boolean OR n.read_at IS NULL)
  AND (sqlc.narg(kind)::text IS NULL OR n.kind = sqlc.narg(kind))
  AND (sqlc.narg(brand_id)::uuid IS NULL OR n.brand_id = sqlc.narg(brand_id))
  AND (n.brand_id IS NULL OR @all_brands::boolean OR n.brand_id = ANY(@brand_ids::uuid[]))
  AND (sqlc.narg(before)::uuid IS NULL OR (n.created_at, n.id) < (SELECT b.created_at, b.id FROM notifications b WHERE b.id = sqlc.narg(before) AND b.user_id = @user_id))
ORDER BY n.created_at DESC, n.id DESC LIMIT @row_limit;

-- name: NotificationUnreadVisible :one
SELECT count(*) FROM notifications WHERE workspace_id = @workspace_id AND user_id = @user_id AND read_at IS NULL AND 'in_app' = ANY(channels)
  AND (brand_id IS NULL OR @all_brands::boolean OR brand_id = ANY(@brand_ids::uuid[]));

-- name: DigestSettingsGet :one
SELECT enabled, hour FROM digest_settings WHERE workspace_id = @workspace_id AND user_id = @user_id;

-- name: DigestSettingsSet :exec
INSERT INTO digest_settings (workspace_id, user_id, enabled, hour) VALUES (@workspace_id, @user_id, @enabled, @hour)
ON CONFLICT (workspace_id, user_id) DO UPDATE SET enabled = EXCLUDED.enabled, hour = EXCLUDED.hour;

-- name: DigestCandidates :many
-- Who could get a digest: confirmed addresses of people who signed in within the last 60 days, who have not switched it
-- off and have had none in the last 20 hours. Their local time is worked out in Go, in pages by member id.
SELECT m.id AS member_id, m.workspace_id, m.user_id, m.all_brands, u.email, u.locale, u.timezone, w.name AS workspace_name, COALESCE(s.hour, 8)::int AS hour,
  (SELECT max(r.local_date) FROM digest_runs r WHERE r.workspace_id = m.workspace_id AND r.user_id = m.user_id)::date AS looked_at
FROM workspace_members m
JOIN users u ON u.id = m.user_id AND u.status = 'active' AND u.deleted_at IS NULL
JOIN workspaces w ON w.id = m.workspace_id AND w.deleted_at IS NULL
LEFT JOIN digest_settings s ON s.workspace_id = m.workspace_id AND s.user_id = m.user_id
WHERE m.status = 'active' AND COALESCE(s.enabled, true) AND u.email_verified_at IS NOT NULL AND u.last_login_at > sqlc.arg(now)::timestamptz - interval '60 days'
  AND NOT EXISTS (SELECT 1 FROM digest_runs r WHERE r.workspace_id = m.workspace_id AND r.user_id = m.user_id AND r.sent AND r.created_at > sqlc.arg(now)::timestamptz - interval '20 hours')
  AND m.id > sqlc.arg(after_member)::uuid
ORDER BY m.id LIMIT @row_limit;

-- name: DigestClaim :execrows
INSERT INTO digest_runs (workspace_id, user_id, local_date, created_at) VALUES (@workspace_id, @user_id, @local_date, @now) ON CONFLICT DO NOTHING;

-- name: DigestSent :exec
UPDATE digest_runs SET sent = true WHERE workspace_id = @workspace_id AND user_id = @user_id AND local_date = @local_date;

-- name: DigestLastSent :one
SELECT max(created_at)::timestamptz FROM digest_runs WHERE workspace_id = @workspace_id AND user_id = @user_id AND sent HAVING count(*) > 0;

-- name: DigestForget :exec
DELETE FROM digest_runs WHERE created_at < @before;

-- name: DigestPermissions :many
SELECT rp.permission_key FROM workspace_members m JOIN role_permissions rp ON rp.role_id = m.role_id WHERE m.id = @member_id;

-- name: DigestBrands :many
SELECT b.id, b.name FROM brands b WHERE b.workspace_id = @workspace_id AND b.status = 'active'
  AND (@all_brands::boolean OR b.id IN (SELECT mb.brand_id FROM workspace_member_brands mb WHERE mb.member_id = @member_id));

-- name: DigestToday :many
SELECT t.scheduled_at, t.brand_id, p.title, count(*) OVER () AS total FROM post_targets t JOIN posts p ON p.id = t.post_id AND p.deleted_at IS NULL
WHERE t.workspace_id = @workspace_id AND t.brand_id = ANY(@brand_ids::uuid[]) AND t.status IN ('SCHEDULED', 'QUEUED')
  AND t.scheduled_at >= @from_time::timestamptz AND t.scheduled_at < @to_time::timestamptz
ORDER BY t.scheduled_at LIMIT 10;

-- name: DigestCounts :one
SELECT
  (SELECT count(*) FROM posts p WHERE p.workspace_id = @workspace_id AND p.brand_id = ANY(@brand_ids::uuid[]) AND p.status = 'PENDING_REVIEW' AND p.deleted_at IS NULL)::int AS waiting,
  count(*) FILTER (WHERE t.status IN ('FAILED', 'UNKNOWN') AND t.updated_at >= @day_ago::timestamptz)::int AS failed,
  count(*) FILTER (WHERE t.status = 'PAUSED' AND t.status_reason_code = 'overdue_needs_decision')::int AS late,
  count(*) FILTER (WHERE t.status = 'PUBLISHED' AND t.published_at >= @yesterday::timestamptz AND t.published_at < @today::timestamptz)::int AS published_yesterday,
  count(*) FILTER (WHERE t.status = 'FAILED' AND t.updated_at >= @yesterday::timestamptz AND t.updated_at < @today::timestamptz)::int AS failed_yesterday
FROM post_targets t JOIN posts p ON p.id = t.post_id AND p.deleted_at IS NULL
WHERE t.workspace_id = @workspace_id AND t.brand_id = ANY(@brand_ids::uuid[]);

-- name: DigestReconnect :many
SELECT display_name, brand_id FROM social_accounts WHERE workspace_id = @workspace_id AND brand_id = ANY(@brand_ids::uuid[]) AND status = 'needs_reconnect' AND deleted_at IS NULL
ORDER BY display_name LIMIT 20;

-- name: DigestNotices :many
SELECT *, count(*) OVER () AS total FROM notifications WHERE workspace_id = @workspace_id AND user_id = @user_id AND 'digest' = ANY(channels)
  AND read_at IS NULL AND created_at > @since AND (brand_id IS NULL OR brand_id = ANY(@brand_ids::uuid[]))
ORDER BY created_at DESC LIMIT 10;
