-- +goose Up
-- Set once the people who run the queue were told that a pause has lasted long.
ALTER TABLE queue_pauses ADD COLUMN alerted_at timestamptz;

-- +goose Down
ALTER TABLE queue_pauses DROP COLUMN alerted_at;
