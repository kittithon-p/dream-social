-- +goose Up
-- Posts more than a day late wait for a person; the managers are told once, collected (NULL = not yet told).
ALTER TABLE post_targets ADD COLUMN overdue_notified_at timestamptz;
CREATE INDEX post_targets_overdue_idx ON post_targets (workspace_id, brand_id)
  WHERE status = 'PAUSED' AND status_reason_code = 'overdue_needs_decision' AND overdue_notified_at IS NULL;

-- +goose Down
DROP INDEX post_targets_overdue_idx;
ALTER TABLE post_targets DROP COLUMN overdue_notified_at;
