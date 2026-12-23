-- +goose Up
-- A replaced secret of a rule's inbound webhook keeps working for a day, so the sender can be changed without a gap.
ALTER TABLE automations ADD COLUMN webhook_secret_prev_enc text;
ALTER TABLE automations ADD COLUMN webhook_secret_prev_expires_at timestamptz;

-- +goose Down
ALTER TABLE automations DROP COLUMN webhook_secret_prev_enc;
ALTER TABLE automations DROP COLUMN webhook_secret_prev_expires_at;
