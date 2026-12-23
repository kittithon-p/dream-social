-- +goose Up
-- A late post that waits for a person is told again after two days and then every week.
ALTER TABLE post_targets ADD COLUMN overdue_reminders integer NOT NULL DEFAULT 0;
CREATE INDEX post_targets_overdue_waiting_idx ON post_targets (overdue_notified_at)
  WHERE status = 'PAUSED' AND status_reason_code = 'overdue_needs_decision';

-- +goose Down
DROP INDEX post_targets_overdue_waiting_idx;
ALTER TABLE post_targets DROP COLUMN overdue_reminders;
