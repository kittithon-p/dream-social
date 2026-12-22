-- +goose Up
-- Set when a person deleted a published post on the platform through Dream Social.
ALTER TABLE post_targets ADD COLUMN removed_at timestamptz;

-- +goose Down
ALTER TABLE post_targets DROP COLUMN removed_at;
