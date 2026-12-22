-- Posts that are too late to go out by themselves.

-- name: ResetOverdueNotice :exec
UPDATE post_targets SET overdue_notified_at = NULL WHERE id = @id;

-- name: ClaimHeldOverdueTargets :many
UPDATE post_targets SET overdue_notified_at = now()
WHERE status = 'PAUSED' AND status_reason_code = 'overdue_needs_decision' AND overdue_notified_at IS NULL
RETURNING workspace_id, brand_id;
