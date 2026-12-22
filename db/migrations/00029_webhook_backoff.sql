-- +goose Up
-- After several failures in a row an endpoint is left alone until this time, so a receiver that is down does not take
-- up deliveries.
ALTER TABLE webhooks ADD COLUMN retry_after timestamptz;

-- +goose Down
ALTER TABLE webhooks DROP COLUMN retry_after;
