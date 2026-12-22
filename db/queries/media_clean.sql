-- Removal of personal metadata (internal/media/clean.go).

-- name: MediaSetCleaned :execrows
-- Matches nothing when the file of the asset was replaced or removed meanwhile.
UPDATE media_assets SET storage_key = @storage_key, mime_type = @mime_type, size_bytes = @size_bytes, width = sqlc.narg(width), height = sqlc.narg(height),
  metadata_cleaned_at = now()
WHERE id = @id AND storage_key = @old_key AND purged_at IS NULL;
