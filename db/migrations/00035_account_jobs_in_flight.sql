-- +goose Up
-- The dispatcher hands out one job per account: it asks for every candidate whether that account has one out already.
CREATE INDEX publishing_jobs_in_flight_idx ON publishing_jobs (social_account_id) WHERE status IN ('dispatched', 'running');

-- +goose Down
DROP INDEX IF EXISTS publishing_jobs_in_flight_idx;
