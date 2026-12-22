-- +goose Up
-- Set once the people who run the queue were told that a pause has lasted long.
ALTER TABLE queue_pauses ADD COLUMN alerted_at timestamptz;
-- Pauses from before the alerts existed are not reported all at once.
UPDATE queue_pauses SET alerted_at = now() WHERE resumed_at IS NULL;

-- +goose Down
ALTER TABLE queue_pauses DROP COLUMN alerted_at;
