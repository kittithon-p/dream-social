-- +goose Up
-- Found by the performance check (docs/PERFORMANCE.md).

-- Analytics reads the published targets of a period.
CREATE INDEX post_targets_published_idx ON post_targets (workspace_id, published_at DESC) WHERE status = 'PUBLISHED';

-- The jobs of a target: only the open ones were indexed, so history, analytics and cascading deletes read every job.
CREATE INDEX publishing_jobs_target_idx ON publishing_jobs (post_target_id);

-- Analytics asks whether a publication time was set by reconciliation or by hand. That is rare.
CREATE INDEX publishing_attempts_late_idx ON publishing_attempts (publishing_job_id) WHERE outcome IN ('reconciled_published', 'resolved_manually');

-- +goose Down
DROP INDEX IF EXISTS publishing_attempts_late_idx;
DROP INDEX IF EXISTS publishing_jobs_target_idx;
DROP INDEX IF EXISTS post_targets_published_idx;
