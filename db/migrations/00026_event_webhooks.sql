-- +goose Up
-- Event webhooks: secret rotation with an overlap, automatic switch-off of endpoints that keep failing, and one row
-- per delivery attempt. Outgoing deliveries keep their body in webhook_deliveries.payload so they can be sent again.
ALTER TABLE webhooks
  ADD COLUMN previous_secret_enc text,
  ADD COLUMN previous_secret_expires_at timestamptz,
  ADD COLUMN failing_since timestamptz,
  ADD COLUMN disabled_at timestamptz,
  ADD COLUMN disabled_reason text;

CREATE TABLE webhook_attempts (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  delivery_id     uuid NOT NULL REFERENCES webhook_deliveries (id) ON DELETE CASCADE,
  at              timestamptz NOT NULL DEFAULT now(),
  ok              boolean NOT NULL,
  response_status integer,
  duration_ms     integer NOT NULL,
  error           text
);
CREATE INDEX webhook_attempts_delivery_idx ON webhook_attempts (delivery_id, at);
CREATE INDEX webhook_deliveries_webhook_idx ON webhook_deliveries (webhook_id, id) WHERE direction = 'outbound';

-- +goose Down
DROP INDEX webhook_deliveries_webhook_idx;
DROP TABLE webhook_attempts;
ALTER TABLE webhooks DROP COLUMN disabled_reason, DROP COLUMN disabled_at, DROP COLUMN failing_since,
  DROP COLUMN previous_secret_expires_at, DROP COLUMN previous_secret_enc;
