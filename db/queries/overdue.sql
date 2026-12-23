-- Posts that are too late to go out by themselves.

-- name: ResetOverdueNotice :exec
UPDATE post_targets SET overdue_notified_at = NULL, overdue_reminders = 0 WHERE id = @id;

-- Waiting targets to tell about: new ones at once, then after two days, then every week.
-- name: ClaimHeldOverdueTargets :many
UPDATE post_targets SET overdue_reminders = CASE WHEN overdue_notified_at IS NULL THEN 0 ELSE overdue_reminders + 1 END,
  overdue_notified_at = sqlc.arg(at_time)::timestamptz
WHERE status = 'PAUSED' AND status_reason_code = 'overdue_needs_decision'
  AND (overdue_notified_at IS NULL
    OR (overdue_reminders = 0 AND overdue_notified_at <= sqlc.arg(at_time)::timestamptz - make_interval(days => 2))
    OR overdue_notified_at <= sqlc.arg(at_time)::timestamptz - make_interval(days => 7))
RETURNING workspace_id, brand_id;
