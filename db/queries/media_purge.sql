-- Removal of the files of deleted media (internal/media/purge.go).

-- name: MediaPurgeCandidates :many
-- Deleted long enough ago, and not used by anything that may still be published: a failed or unknown destination can
-- be sent again, so it holds its files too.
SELECT m.* FROM media_assets m JOIN brands b ON b.id = m.brand_id
WHERE (m.deleted_at < @deleted_before OR b.deleted_at < @deleted_before) AND m.purged_at IS NULL AND m.storage_driver = @storage_driver AND m.bucket = @bucket
  AND NOT EXISTS (SELECT 1 FROM post_media pm JOIN post_targets t ON t.post_version_id = pm.post_version_id JOIN posts p ON p.id = t.post_id
                  WHERE pm.media_asset_id = m.id AND p.deleted_at IS NULL AND b.deleted_at IS NULL AND t.status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PAUSED', 'UNKNOWN', 'FAILED'))
ORDER BY COALESCE(m.deleted_at, b.deleted_at) LIMIT @row_limit;

-- name: MediaMarkPurged :exec
UPDATE media_assets SET purged_at = now() WHERE id = @id;

-- name: MediaAbandonUploads :many
-- Uploads that were started and never completed. Claimed first, so that completing one at the same moment loses.
UPDATE media_assets SET deleted_at = now()
WHERE id IN (SELECT a.id FROM media_assets a WHERE a.status = 'uploading' AND a.deleted_at IS NULL AND a.created_at < @created_before
             AND a.storage_driver = @storage_driver AND a.bucket = @bucket ORDER BY a.created_at LIMIT @row_limit FOR UPDATE SKIP LOCKED)
RETURNING *;

-- name: MediaKeysInUse :many
-- Which of these object keys still belong to an upload in progress.
SELECT storage_key FROM media_assets WHERE bucket = @bucket AND storage_key = ANY(@keys::text[]) AND deleted_at IS NULL;

-- name: VersionHasDeletedMedia :one
SELECT EXISTS (SELECT 1 FROM post_media pm JOIN media_assets m ON m.id = pm.media_asset_id
  WHERE pm.post_version_id = @post_version_id AND m.deleted_at IS NOT NULL);

-- name: MediaRefusedUploads :many
-- Refused files keep their row, so that the reason stays visible, but not their bytes.
SELECT * FROM media_assets WHERE status = 'quarantined' AND purged_at IS NULL AND created_at < @created_before
  AND storage_driver = @storage_driver AND bucket = @bucket ORDER BY created_at LIMIT @row_limit;
