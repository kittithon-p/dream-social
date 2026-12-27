-- name: CreateMediaAsset :one
INSERT INTO media_assets (workspace_id, brand_id, folder_id, kind, purpose, status, storage_driver, bucket, storage_key, original_name, mime_type, size_bytes,
  width, height, duration_ms, sha256, alt_text, tags, metadata, uploaded_by)
VALUES (@workspace_id, @brand_id, sqlc.narg(folder_id), @kind, @purpose, @status, @storage_driver, @bucket, @storage_key, @original_name, @mime_type, @size_bytes,
  sqlc.narg(width), sqlc.narg(height), sqlc.narg(duration_ms), sqlc.narg(sha256), @alt_text, @tags, @metadata, sqlc.narg(uploaded_by))
RETURNING *;

-- name: GetMediaAsset :one
SELECT * FROM media_assets WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: GetMediaAssetsByIDs :many
SELECT * FROM media_assets WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND id = ANY(@ids::uuid[]) AND deleted_at IS NULL;

-- name: ListMediaAssets :many
SELECT * FROM media_assets WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND (sqlc.narg(brand_id)::uuid IS NULL OR brand_id = sqlc.narg(brand_id)::uuid)
  AND (sqlc.narg(folder_id)::uuid IS NULL OR folder_id = sqlc.narg(folder_id)::uuid)
  AND (sqlc.narg(kind)::text IS NULL OR kind = sqlc.narg(kind)::text)
  AND (sqlc.narg(tag)::text IS NULL OR sqlc.narg(tag)::text = ANY(tags))
  AND (sqlc.narg(search)::text IS NULL OR original_name ILIKE '%' || sqlc.narg(search)::text || '%' OR alt_text ILIKE '%' || sqlc.narg(search)::text || '%')
  AND (sqlc.narg(cursor_id)::uuid IS NULL OR id < sqlc.narg(cursor_id)::uuid)
ORDER BY id DESC LIMIT @row_limit;

-- name: FindMediaBySHA :one
SELECT * FROM media_assets WHERE brand_id = $1 AND sha256 = $2 AND deleted_at IS NULL ORDER BY created_at LIMIT 1;

-- name: UpdateMediaAsset :one
UPDATE media_assets SET alt_text = @alt_text, tags = @tags, folder_id = sqlc.narg(folder_id) WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL RETURNING *;

-- name: SetMediaProcessed :exec
UPDATE media_assets SET status = @status, width = sqlc.narg(width), height = sqlc.narg(height), duration_ms = sqlc.narg(duration_ms), variants = @variants,
  metadata = @metadata, processing_error = sqlc.narg(processing_error), duplicate_of = sqlc.narg(duplicate_of) WHERE id = @id;

-- name: SoftDeleteMediaAsset :execrows
UPDATE media_assets SET deleted_at = now() WHERE media_assets.workspace_id = $1 AND media_assets.id = $2 AND media_assets.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM post_media pm JOIN post_targets t ON t.post_version_id = pm.post_version_id
                  WHERE pm.media_asset_id = media_assets.id AND t.status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PAUSED'));

-- name: MediaUsage :many
SELECT DISTINCT p.id AS post_id, p.title, p.status, v.version_no FROM post_media pm JOIN post_versions v ON v.id = pm.post_version_id JOIN posts p ON p.id = v.post_id
WHERE pm.media_asset_id = $1 AND p.deleted_at IS NULL ORDER BY p.id DESC LIMIT 50;

-- name: CreateMediaFolder :one
INSERT INTO media_folders (workspace_id, brand_id, parent_id, name, created_by) VALUES (@workspace_id, @brand_id, sqlc.narg(parent_id), @name, sqlc.narg(created_by)) RETURNING *;

-- name: ListMediaFolders :many
SELECT * FROM media_folders WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND deleted_at IS NULL ORDER BY name;

-- name: SoftDeleteMediaFolder :execrows
UPDATE media_folders SET deleted_at = now() WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: SetMediaStorageKey :exec
UPDATE media_assets SET storage_key = @storage_key WHERE id = @id AND deleted_at IS NULL;
