-- +goose Up
-- A post whose text is only true until it expires ("3 days left") is never published late, whatever the brand's
-- "block expired content" rule says. Set by reminders; replaces the lookup in tcas_reminders.
ALTER TABLE posts ADD COLUMN strict_expiry boolean NOT NULL DEFAULT false;
UPDATE posts SET strict_expiry = true WHERE id IN (SELECT post_id FROM tcas_reminders WHERE post_id IS NOT NULL);
UPDATE posts SET strict_expiry = true WHERE id IN
  (SELECT (output ->> 'post_id')::uuid FROM automation_runs WHERE output ? 'reminder_key' AND output ->> 'post_id' IS NOT NULL);

-- +goose Down
ALTER TABLE posts DROP COLUMN strict_expiry;
