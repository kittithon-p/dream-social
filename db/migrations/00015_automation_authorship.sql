-- +goose Up
-- Who last wrote a rule's content, and whether that was an AI client: the text of such a rule is AI text and the
-- editor counts as the author of what the rule submits.
ALTER TABLE automations ADD COLUMN updated_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
  ADD COLUMN ai_authored boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE automations DROP COLUMN updated_by_user_id, DROP COLUMN ai_authored;
