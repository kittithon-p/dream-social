-- +goose Up
-- A time of a repeating post that was planned and free when a blackout period or a holiday was set over it keeps its
-- time: the post for it is made and goes out. Every other posting rule still counts for it.
ALTER TABLE post_occurrences ADD COLUMN ignore_periods boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE post_occurrences DROP COLUMN ignore_periods;
