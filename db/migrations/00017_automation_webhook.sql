-- +goose Up
-- Secret of the inbound webhook of a rule with trigger webhook_received (AAD automation:<id>:webhook_secret).
ALTER TABLE automations ADD COLUMN webhook_secret_enc text;

-- Responses with a one-time webhook secret used to be kept for replays in clear text; they are now never stored.
DELETE FROM idempotency_keys WHERE position('"webhook_secret":'::bytea IN response_body) > 0;

-- +goose Down
ALTER TABLE automations DROP COLUMN webhook_secret_enc;
