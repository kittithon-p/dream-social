-- name: CreatePost :one
INSERT INTO posts (strict_expiry, workspace_id, brand_id, campaign_id, title, content_kind, expires_at, source, duplicated_from, created_by_type, created_by_user_id, created_by_api_key_id)
VALUES (@strict_expiry, @workspace_id, @brand_id, sqlc.narg(campaign_id), @title, @content_kind, sqlc.narg(expires_at), @source, sqlc.narg(duplicated_from), @created_by_type, sqlc.narg(created_by_user_id), sqlc.narg(created_by_api_key_id))
RETURNING *;

-- name: GetPost :one
SELECT * FROM posts WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: GetPostForUpdate :one
SELECT * FROM posts WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL FOR UPDATE;

-- name: GetPostByIDForUpdate :one
SELECT * FROM posts WHERE id = $1 FOR UPDATE;

-- name: ListPosts :many
SELECT * FROM posts WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND (sqlc.narg(brand_id)::uuid IS NULL OR brand_id = sqlc.narg(brand_id)::uuid)
  AND (sqlc.narg(statuses)::text[] IS NULL OR status = ANY(sqlc.narg(statuses)::text[]))
  AND (sqlc.narg(campaign_id)::uuid IS NULL OR campaign_id = sqlc.narg(campaign_id)::uuid)
  AND (sqlc.narg(search)::text IS NULL OR title ILIKE '%' || sqlc.narg(search)::text || '%')
  AND (sqlc.narg(cursor_id)::uuid IS NULL OR id < sqlc.narg(cursor_id)::uuid)
ORDER BY id DESC LIMIT @row_limit;

-- name: UpdatePostMeta :one
UPDATE posts SET title = @title, content_kind = @content_kind, campaign_id = sqlc.narg(campaign_id), expires_at = sqlc.narg(expires_at), lock_version = lock_version + 1
WHERE id = @id RETURNING *;

-- name: SetPostCurrentVersion :exec
UPDATE posts SET current_version_id = @version_id, lock_version = lock_version + 1 WHERE id = @id;

-- name: SetPostStatus :exec
UPDATE posts SET status = @status, status_reason = sqlc.narg(status_reason), status_reason_code = sqlc.narg(status_reason_code), status_reason_params = sqlc.narg(status_reason_params), status_changed_at = now(),
  approved_version_id = CASE WHEN @clear_approval::boolean THEN NULL ELSE approved_version_id END
WHERE id = @id;

-- name: SetPostApprovedVersion :exec
UPDATE posts SET approved_version_id = @version_id, status = 'APPROVED', status_reason = NULL, status_reason_code = NULL, status_reason_params = NULL, status_changed_at = now() WHERE id = @id;

-- name: MarkPostFirstPublished :exec
UPDATE posts SET first_published_at = COALESCE(first_published_at, now()) WHERE id = $1;

-- name: SoftDeletePost :exec
UPDATE posts SET deleted_at = now() WHERE id = $1;

-- name: CountPostsByStatus :many
SELECT status, count(*)::bigint AS total FROM posts WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
GROUP BY status;

-- name: NextVersionNo :one
SELECT COALESCE(max(version_no), 0)::int + 1 FROM post_versions WHERE post_id = $1;

-- name: CreatePostVersion :one
INSERT INTO post_versions (workspace_id, brand_id, post_id, version_no, caption, first_comment, link_url, utm, campaign_utm, hashtags, platform_overrides, content_hash, change_note,
  created_by_type, created_by_user_id, created_by_api_key_id)
VALUES (@workspace_id, @brand_id, @post_id, @version_no, @caption, @first_comment, sqlc.narg(link_url), @utm, @campaign_utm, @hashtags, @platform_overrides, @content_hash, @change_note,
  @created_by_type, sqlc.narg(created_by_user_id), sqlc.narg(created_by_api_key_id))
RETURNING *;

-- name: GetPostVersion :one
SELECT * FROM post_versions WHERE id = $1;

-- name: ListPostVersions :many
SELECT * FROM post_versions WHERE post_id = $1 ORDER BY version_no DESC;

-- name: CreatePostTarget :one
INSERT INTO post_targets (workspace_id, brand_id, post_id, post_version_id, social_account_id, provider, content_format, caption_override, first_comment_override, options, status, scheduled_at)
VALUES (@workspace_id, @brand_id, @post_id, @post_version_id, @social_account_id, @provider, @content_format, sqlc.narg(caption_override), sqlc.narg(first_comment_override), @options, @status, sqlc.narg(scheduled_at))
RETURNING *;

-- name: ListTargetsForVersion :many
SELECT t.*, a.display_name AS account_name, a.username AS account_username, a.publish_mode AS account_publish_mode
FROM post_targets t JOIN social_accounts a ON a.id = t.social_account_id
WHERE t.post_version_id = $1 ORDER BY t.provider, a.display_name;

-- name: ListTargetsForPost :many
SELECT t.*, a.display_name AS account_name, a.username AS account_username, a.publish_mode AS account_publish_mode
FROM post_targets t JOIN social_accounts a ON a.id = t.social_account_id
WHERE t.post_id = $1 ORDER BY t.created_at DESC, t.provider;

-- name: GetPostTarget :one
SELECT * FROM post_targets WHERE id = $1;

-- name: GetPostTargetForUpdate :one
SELECT * FROM post_targets WHERE id = $1 FOR UPDATE;

-- name: SetTargetStatus :exec
UPDATE post_targets SET status = @status, status_reason = sqlc.narg(status_reason), status_reason_code = sqlc.narg(status_reason_code), status_reason_params = sqlc.narg(status_reason_params), last_error_code = sqlc.narg(last_error_code),
  last_error_message = sqlc.narg(last_error_message), scheduled_at = COALESCE(sqlc.narg(scheduled_at), scheduled_at)
WHERE id = @id;

-- name: SetVersionTargetsStatus :exec
UPDATE post_targets SET status = @status, status_reason = sqlc.narg(status_reason), status_reason_code = sqlc.narg(status_reason_code), status_reason_params = sqlc.narg(status_reason_params) WHERE post_version_id = @post_version_id AND status = ANY(@from_statuses::text[]);

-- name: ScheduleTarget :exec
UPDATE post_targets SET status = 'SCHEDULED', scheduled_at = @scheduled_at, status_reason = NULL, status_reason_code = NULL, status_reason_params = NULL WHERE id = @id;

-- name: MarkTargetPublished :exec
UPDATE post_targets SET status = 'PUBLISHED', external_post_id = sqlc.narg(external_post_id), external_url = sqlc.narg(external_url),
  published_at = COALESCE(sqlc.narg(published_at), now()), status_reason = NULL, status_reason_code = NULL, status_reason_params = NULL, last_error_code = NULL, last_error_message = NULL
WHERE id = @id;

-- name: IncrementTargetAttempts :exec
UPDATE post_targets SET attempt_count = attempt_count + 1 WHERE id = $1;

-- name: AccountTargetsInWindow :many
SELECT t.id, t.post_id, t.scheduled_at, t.content_format FROM post_targets t
WHERE t.social_account_id = @social_account_id AND t.id <> COALESCE(sqlc.narg(exclude_id)::uuid, '00000000-0000-0000-0000-000000000000'::uuid)
  AND t.status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PUBLISHED', 'PAUSED', 'UNKNOWN')
  AND COALESCE(t.published_at, t.scheduled_at) BETWEEN @from_at AND @to_at
ORDER BY COALESCE(t.published_at, t.scheduled_at);

-- name: RecentPublishedHashes :many
SELECT v.content_hash, t.social_account_id, t.post_id FROM post_targets t JOIN post_versions v ON v.id = t.post_version_id
WHERE t.social_account_id = ANY(@account_ids::uuid[]) AND t.post_id <> @exclude_post_id
  AND t.status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PUBLISHED', 'UNKNOWN')
  -- The window lies between the times the two copies go out, before or after; when a row was last written says nothing.
  AND COALESCE(t.published_at, t.scheduled_at, t.updated_at) > @from_at::timestamptz
  AND COALESCE(t.published_at, t.scheduled_at, t.updated_at) < @to_at::timestamptz
  -- The posts of one series, its source included, repeat on purpose.
  AND NOT EXISTS (SELECT 1 FROM post_occurrences me JOIN post_series s ON s.id = me.series_id
    WHERE me.post_id = @exclude_post_id
      AND (s.source_post_id = t.post_id OR EXISTS (SELECT 1 FROM post_occurrences o WHERE o.series_id = s.id AND o.post_id = t.post_id)))
  AND NOT EXISTS (SELECT 1 FROM post_series s JOIN post_occurrences o ON o.series_id = s.id
    WHERE s.source_post_id = @exclude_post_id AND o.post_id = t.post_id);

-- name: CalendarTargets :many
SELECT t.id, t.post_id, t.social_account_id, t.provider, t.content_format, t.status, t.scheduled_at, t.published_at, t.external_url,
  p.brand_id, p.title, p.campaign_id, p.content_kind, a.display_name AS account_name, v.caption
FROM post_targets t JOIN posts p ON p.id = t.post_id JOIN social_accounts a ON a.id = t.social_account_id JOIN post_versions v ON v.id = t.post_version_id
WHERE p.workspace_id = @workspace_id AND p.deleted_at IS NULL AND p.current_version_id = t.post_version_id
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR p.brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND COALESCE(t.published_at, t.scheduled_at) >= @from_at AND COALESCE(t.published_at, t.scheduled_at) < @to_at
ORDER BY COALESCE(t.published_at, t.scheduled_at);

-- name: AddPostMedia :exec
INSERT INTO post_media (workspace_id, brand_id, post_version_id, media_asset_id, target_social_account_id, position, alt_text, crop)
VALUES (@workspace_id, @brand_id, @post_version_id, @media_asset_id, sqlc.narg(target_social_account_id), @position, @alt_text, @crop);

-- name: ListPostMedia :many
SELECT pm.*, m.kind, m.mime_type, m.storage_driver, m.bucket, m.storage_key, m.size_bytes, m.width, m.height, m.duration_ms, m.status AS asset_status, m.metadata AS asset_metadata, m.metadata_cleaned_at
FROM post_media pm JOIN media_assets m ON m.id = pm.media_asset_id WHERE pm.post_version_id = $1 ORDER BY pm.target_social_account_id NULLS FIRST, pm.position;

-- name: CreateCampaign :one
INSERT INTO campaigns (workspace_id, brand_id, name, description, color, status, starts_on, ends_on, utm_campaign, created_by)
VALUES (@workspace_id, @brand_id, @name, @description, @color, @status, sqlc.narg(starts_on), sqlc.narg(ends_on), sqlc.narg(utm_campaign), sqlc.narg(created_by)) RETURNING *;

-- name: ListCampaigns :many
SELECT * FROM campaigns WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[])) ORDER BY created_at DESC;

-- name: GetCampaign :one
SELECT * FROM campaigns WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: UpdateCampaign :one
UPDATE campaigns SET name = @name, description = @description, color = @color, status = @status, starts_on = sqlc.narg(starts_on), ends_on = sqlc.narg(ends_on),
  utm_campaign = sqlc.narg(utm_campaign) WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL RETURNING *;

-- name: SoftDeleteCampaign :execrows
UPDATE campaigns SET deleted_at = now() WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: CreateTemplate :one
INSERT INTO content_templates (workspace_id, brand_id, name, body, platform_overrides, hashtags, created_by)
VALUES (@workspace_id, sqlc.narg(brand_id), @name, @body, @platform_overrides, @hashtags, sqlc.narg(created_by)) RETURNING *;

-- name: ListTemplates :many
SELECT * FROM content_templates WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (brand_id IS NULL OR sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[])) ORDER BY name;

-- name: GetTemplate :one
SELECT * FROM content_templates WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: SoftDeleteTemplate :execrows
UPDATE content_templates SET deleted_at = now() WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;
