-- Queries added by the content API (social accounts, posts, approval, media, notifications). Append-only.

-- name: GetMediaAssetByID :one
SELECT * FROM media_assets WHERE id = $1 AND deleted_at IS NULL;

-- name: FindDuplicateMedia :one
SELECT * FROM media_assets WHERE brand_id = @brand_id AND sha256 = @sha256 AND id <> @id AND deleted_at IS NULL
  AND status IN ('processing', 'ready') ORDER BY created_at LIMIT 1;

-- name: MarkMediaUploaded :one
UPDATE media_assets SET status = 'processing', kind = @kind, mime_type = @mime_type, size_bytes = @size_bytes, sha256 = sqlc.narg(sha256),
  width = sqlc.narg(width), height = sqlc.narg(height), duplicate_of = sqlc.narg(duplicate_of), metadata = @metadata
WHERE workspace_id = @workspace_id AND id = @id AND status = 'uploading' AND deleted_at IS NULL RETURNING *;

-- name: QuarantineMedia :execrows
UPDATE media_assets SET status = 'quarantined', processing_error = @processing_error, mime_type = @mime_type
WHERE workspace_id = @workspace_id AND id = @id AND status = 'uploading';

-- name: SetMediaHash :exec
UPDATE media_assets SET sha256 = @sha256, duplicate_of = sqlc.narg(duplicate_of) WHERE id = @id;

-- name: GetMediaFolder :one
SELECT * FROM media_folders WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: UpdateMediaFolder :one
UPDATE media_folders SET name = @name, parent_id = sqlc.narg(parent_id) WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL RETURNING *;

-- name: MediaFolderAncestors :many
WITH RECURSIVE up AS (
  SELECT f.id, f.parent_id, 1 AS depth FROM media_folders f WHERE f.id = @folder_id
  UNION ALL
  SELECT f.id, f.parent_id, up.depth + 1 FROM media_folders f JOIN up ON f.id = up.parent_id WHERE up.depth < 64
)
SELECT up.id FROM up;

-- name: GetSocialAccountByExternal :one
SELECT * FROM social_accounts WHERE workspace_id = @workspace_id AND provider = @provider AND external_account_id = @external_account_id AND deleted_at IS NULL;

-- name: UpdateSocialAccountProfile :one
UPDATE social_accounts SET display_name = @display_name, username = sqlc.narg(username), avatar_url = sqlc.narg(avatar_url),
  account_type = sqlc.narg(account_type), status = 'active', last_error_code = NULL, last_validated_at = now(), health_failures = 0, health_failed_at = NULL,
  network_account_id = COALESCE(sqlc.narg(network_account_id), network_account_id)
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL RETURNING *;

-- name: CountActiveTargetsForAccount :one
SELECT count(*) FROM post_targets WHERE social_account_id = $1 AND status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PAUSED');

-- name: DeleteSocialCredential :exec
DELETE FROM social_credentials WHERE social_account_id = $1;

-- name: UpdateTemplate :one
UPDATE content_templates SET name = @name, body = @body, platform_overrides = @platform_overrides, hashtags = @hashtags
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL RETURNING *;

-- name: ListQueueTargets :many
SELECT t.id, t.post_id, t.social_account_id, t.provider, t.content_format, t.status, t.status_reason, t.status_reason_code, t.status_reason_params, t.scheduled_at,
  p.brand_id, p.title, p.content_kind, a.display_name AS account_name, v.caption
FROM post_targets t JOIN posts p ON p.id = t.post_id JOIN social_accounts a ON a.id = t.social_account_id JOIN post_versions v ON v.id = t.post_version_id
WHERE p.workspace_id = @workspace_id AND p.deleted_at IS NULL AND p.current_version_id = t.post_version_id
  AND t.status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PAUSED')
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR p.brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
ORDER BY t.scheduled_at NULLS LAST, t.id LIMIT @row_limit;

-- name: GetQueuePause :one
SELECT * FROM queue_pauses WHERE workspace_id = $1 AND id = $2;

-- name: ListActiveTargetIDsForVersion :many
SELECT id FROM post_targets WHERE post_version_id = $1 AND status IN ('SCHEDULED', 'QUEUED', 'PAUSED');

-- name: LatestApprovedRequestForVersion :one
SELECT * FROM approval_requests WHERE post_id = @post_id AND post_version_id = @post_version_id AND status = 'approved'
ORDER BY decided_at DESC NULLS LAST LIMIT 1 FOR UPDATE;

-- name: LatestApprovalRequestForPost :one
SELECT * FROM approval_requests WHERE post_id = $1 ORDER BY submitted_at DESC LIMIT 1;

-- name: MarkNotificationEmailed :exec
UPDATE notifications SET emailed_at = now(), channels = array_append(channels, 'email') WHERE id = $1;

-- name: CreateNotificationReturning :one
INSERT INTO notifications (workspace_id, user_id, brand_id, type, severity, title, body, link_path, data)
VALUES (@workspace_id, @user_id, sqlc.narg(brand_id), @type, @severity, @title, @body, sqlc.narg(link_path), @data) RETURNING *;

-- name: ClearMediaFolderAssets :exec
UPDATE media_assets SET folder_id = NULL WHERE workspace_id = @workspace_id AND folder_id = ANY(@folder_ids::uuid[]);

-- name: MediaFolderDescendants :many
WITH RECURSIVE down AS (
  SELECT f.id, 1 AS depth FROM media_folders f WHERE f.workspace_id = @workspace_id AND f.id = @folder_id AND f.deleted_at IS NULL
  UNION ALL
  SELECT f.id, down.depth + 1 FROM media_folders f JOIN down ON f.parent_id = down.id WHERE f.deleted_at IS NULL AND down.depth < 64
)
SELECT down.id FROM down;

-- name: SoftDeleteMediaFolders :execrows
UPDATE media_folders SET deleted_at = now() WHERE workspace_id = @workspace_id AND id = ANY(@ids::uuid[]) AND deleted_at IS NULL;
