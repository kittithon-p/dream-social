-- Queries of the video conversion in internal/media.

-- name: MediaSwapRendition :execrows
-- Replaces the file of an asset that is still processing by its converted rendition. It matches nothing when another
-- delivery of the same task, or a deletion, came first.
UPDATE media_assets SET storage_key = @new_key, mime_type = @mime_type, size_bytes = @size_bytes, width = @width, height = @height,
  duration_ms = @duration_ms, metadata = @metadata, variants = @variants, status = 'ready', processing_error = NULL
WHERE id = @id AND status = 'processing' AND storage_key = @old_key AND deleted_at IS NULL;

-- name: MediaFinishProcessing :execrows
-- Ends processing without a rendition.
UPDATE media_assets SET status = @status, metadata = @metadata, processing_error = sqlc.narg(processing_error), variants = @variants,
  width = COALESCE(sqlc.narg(width), width), height = COALESCE(sqlc.narg(height), height), duration_ms = COALESCE(sqlc.narg(duration_ms), duration_ms)
WHERE id = @id AND status = 'processing' AND deleted_at IS NULL;

-- name: MediaRecordAttempt :execrows
-- Counted before the work starts, so that a conversion that kills the process is not tried for ever.
UPDATE media_assets SET metadata = @metadata WHERE id = @id AND status = 'processing' AND deleted_at IS NULL;

-- name: MediaTranscoderActive :one
-- True when a transcoder worked on some video lately (it records each start and result on the asset).
SELECT EXISTS (SELECT 1 FROM media_assets WHERE kind = 'video' AND updated_at > @since
  AND (metadata -> 'video' -> 'attempts' IS NOT NULL OR metadata -> 'video' ->> 'status' IN ('ok', 'converted', 'unconverted')));

-- Shape and length read from the file itself. A conversion that replaced the object in between wins.
-- name: SetMediaVideoInfo :exec
UPDATE media_assets SET width = COALESCE(width, sqlc.narg(width)), height = COALESCE(height, sqlc.narg(height)),
  duration_ms = COALESCE(duration_ms, sqlc.narg(duration_ms)),
  metadata = metadata || jsonb_build_object('video_boxes', @readable::boolean)
WHERE id = @id AND storage_key = @storage_key;

-- name: ListUndescribedVideos :many
SELECT id FROM media_assets WHERE kind = 'video' AND status = 'ready' AND width IS NULL AND deleted_at IS NULL
  AND NOT metadata ? 'video_boxes' ORDER BY created_at DESC LIMIT @max_rows::int;
