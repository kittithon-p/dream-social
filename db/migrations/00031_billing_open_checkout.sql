-- +goose Up
-- The payment page that was last opened: it is closed before another one is made, so that only one can be paid.
ALTER TABLE workspace_subscriptions ADD COLUMN checkout_session_id text;

-- +goose Down
ALTER TABLE workspace_subscriptions DROP COLUMN checkout_session_id;
