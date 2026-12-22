-- +goose Up
-- A platform's answer to a publishing request was lost and nobody has found out since whether the post exists. Until
-- someone does, the target may only end as published or unknown.
ALTER TABLE publishing_jobs ADD COLUMN answer_lost boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE publishing_jobs DROP COLUMN IF EXISTS answer_lost;
