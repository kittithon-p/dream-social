-- +goose Up
-- Who took a published post down, and whether it was only recorded here because it was deleted on the platform by hand.
ALTER TABLE post_targets ADD COLUMN removed_by uuid REFERENCES users (id) ON DELETE SET NULL,
  ADD COLUMN removed_by_hand boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE post_targets DROP COLUMN removed_by, DROP COLUMN removed_by_hand;
