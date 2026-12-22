-- +goose Up
-- Why a post or target is in its status, as a code plus parameters the reader's language renders. status_reason keeps
-- the English text (and, for rows written before this, the text they already had). Codes and parameter names are stored
-- data: add new ones, never rename or change their meaning.
ALTER TABLE posts ADD COLUMN status_reason_code text, ADD COLUMN status_reason_params jsonb;
ALTER TABLE post_targets ADD COLUMN status_reason_code text, ADD COLUMN status_reason_params jsonb;

-- +goose Down
ALTER TABLE post_targets DROP COLUMN status_reason_params, DROP COLUMN status_reason_code;
ALTER TABLE posts DROP COLUMN status_reason_params, DROP COLUMN status_reason_code;
