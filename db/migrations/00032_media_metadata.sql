-- +goose Up
-- When the personal metadata (EXIF, GPS, XMP, comments) was removed from the file of an asset. Files without it are
-- never signed for anybody outside and are cleaned before they are published. The scheduler works through existing
-- files a few at a time; nothing is queued here, because the old worker may still be running during the update.
ALTER TABLE media_assets
  ADD COLUMN metadata_cleaned_at timestamptz,
  ADD COLUMN metadata_clean_attempts integer NOT NULL DEFAULT 0,
  -- Replaced files, kept until the links to them have run out and then removed by the purge.
  ADD COLUMN stale_keys text[] NOT NULL DEFAULT '{}',
  ADD COLUMN stale_since timestamptz;
CREATE INDEX media_assets_clean_idx ON media_assets (metadata_clean_attempts, id) WHERE metadata_cleaned_at IS NULL AND deleted_at IS NULL AND purged_at IS NULL;
CREATE INDEX media_assets_stale_idx ON media_assets (stale_since) WHERE stale_since IS NOT NULL;

-- +goose Down
DROP INDEX media_assets_stale_idx;
DROP INDEX media_assets_clean_idx;
ALTER TABLE media_assets DROP COLUMN stale_since, DROP COLUMN stale_keys, DROP COLUMN metadata_clean_attempts, DROP COLUMN metadata_cleaned_at;
