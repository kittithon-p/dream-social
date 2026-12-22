-- +goose Up
-- How often a job failed before it could start. Such a job waits longer each time, so that it does not keep the other
-- posts of its account from going out, and is given up after a few tries.
ALTER TABLE publishing_jobs ADD COLUMN prepare_failures integer NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE publishing_jobs DROP COLUMN IF EXISTS prepare_failures;
