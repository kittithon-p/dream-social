-- +goose Up
-- When the personal metadata (EXIF, GPS, XMP, comments) was removed from the file of an asset. Files without it are
-- never signed for anybody outside and are cleaned before they are published.
ALTER TABLE media_assets ADD COLUMN metadata_cleaned_at timestamptz;

-- Clean what is there already, in the worker.
INSERT INTO outbox_events (workspace_id, topic, payload)
SELECT workspace_id, 'media.clean', jsonb_build_object('asset_id', id) FROM media_assets
WHERE status IN ('processing', 'ready') AND purged_at IS NULL;

-- +goose Down
DELETE FROM outbox_events WHERE topic = 'media.clean';
ALTER TABLE media_assets DROP COLUMN metadata_cleaned_at;
