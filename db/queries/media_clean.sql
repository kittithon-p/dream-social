-- Removal of personal metadata (internal/media/clean.go).

-- name: MediaSetCleaned :execrows
-- Matches nothing when the file of the asset was replaced or removed meanwhile. Files that are no longer the asset's
-- are remembered and removed later.
UPDATE media_assets SET storage_key = @storage_key, mime_type = @mime_type, size_bytes = @size_bytes, width = sqlc.narg(width), height = sqlc.narg(height),
  metadata_cleaned_at = now(),
  stale_keys = stale_keys || @extra_stale::text[] || CASE WHEN storage_key <> @storage_key THEN ARRAY[storage_key] ELSE ARRAY[]::text[] END,
  stale_since = CASE WHEN storage_key <> @storage_key OR cardinality(@extra_stale::text[]) > 0 THEN now() ELSE stale_since END
WHERE id = @id AND storage_key = @old_key AND purged_at IS NULL;

-- name: MediaCleanPending :one
SELECT count(*) FROM outbox_events WHERE topic = 'media.clean' AND status IN ('pending', 'dispatched');

-- name: MediaClaimUncleaned :many
-- A few files that still carry metadata. A new upload is left to its own processing for a while.
UPDATE media_assets SET metadata_clean_attempts = metadata_clean_attempts + 1
WHERE id IN (SELECT a.id FROM media_assets a WHERE a.metadata_cleaned_at IS NULL AND a.deleted_at IS NULL AND a.purged_at IS NULL
    AND (a.status = 'ready' OR (a.status = 'processing' AND a.created_at < now() - interval '15 minutes'))
    AND a.metadata_clean_attempts < 5 ORDER BY a.metadata_clean_attempts, random() LIMIT @row_limit FOR UPDATE SKIP LOCKED)
RETURNING id, workspace_id;

-- name: MediaUncleanedExists :one
SELECT EXISTS (SELECT 1 FROM media_assets WHERE metadata_cleaned_at IS NULL AND deleted_at IS NULL AND purged_at IS NULL
  AND (status = 'ready' OR (status = 'processing' AND created_at < now() - interval '15 minutes')) AND metadata_clean_attempts < 5);

-- name: MediaStale :many
SELECT * FROM media_assets WHERE stale_since < @stale_before AND storage_driver = @storage_driver AND bucket = @bucket ORDER BY stale_since LIMIT @row_limit;

-- name: MediaClearStale :exec
UPDATE media_assets SET stale_keys = '{}', stale_since = NULL WHERE id = @id AND stale_keys = @stale_keys::text[];

-- name: MediaCleanGiveBack :exec
UPDATE media_assets SET metadata_clean_attempts = greatest(metadata_clean_attempts - 1, 0) WHERE id = @id;
