-- +goose Up
-- Set when the objects of a deleted asset have been removed from storage.
ALTER TABLE media_assets ADD COLUMN purged_at timestamptz;
CREATE INDEX media_assets_purge_idx ON media_assets (deleted_at) WHERE deleted_at IS NOT NULL AND purged_at IS NULL;

-- +goose Down
DROP INDEX media_assets_purge_idx;
ALTER TABLE media_assets DROP COLUMN purged_at;
