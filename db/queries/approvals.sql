-- name: CreateApprovalRequest :one
INSERT INTO approval_requests (workspace_id, brand_id, post_id, post_version_id, content_hash, policy_snapshot, risk_level, levels_required, status,
  submitted_by_type, submitted_by_user_id, submitted_by_api_key_id, due_at)
VALUES (@workspace_id, @brand_id, @post_id, @post_version_id, @content_hash, @policy_snapshot, @risk_level, @levels_required, 'pending',
  @submitted_by_type, sqlc.narg(submitted_by_user_id), sqlc.narg(submitted_by_api_key_id), sqlc.narg(due_at))
RETURNING *;

-- name: GetOpenApprovalForPost :one
SELECT * FROM approval_requests WHERE post_id = $1 AND status = 'pending' FOR UPDATE;

-- name: GetApprovalRequest :one
SELECT * FROM approval_requests WHERE workspace_id = $1 AND id = $2;

-- name: UpdateApprovalRequest :exec
UPDATE approval_requests SET status = @status, levels_approved = @levels_approved, decided_at = CASE WHEN @status <> 'pending' THEN now() ELSE decided_at END WHERE id = @id;

-- name: SupersedeOpenApprovals :execrows
UPDATE approval_requests SET status = 'superseded', decided_at = now() WHERE post_id = $1 AND status = 'pending';

-- name: ListPendingApprovals :many
SELECT r.*, p.title, p.content_kind, v.caption, v.version_no FROM approval_requests r JOIN posts p ON p.id = r.post_id JOIN post_versions v ON v.id = r.post_version_id
WHERE r.workspace_id = @workspace_id AND r.status = 'pending' AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR r.brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
ORDER BY r.submitted_at;

-- name: ListApprovalsForPost :many
SELECT * FROM approval_requests WHERE post_id = $1 ORDER BY submitted_at DESC;

-- name: InsertApprovalHistory :one
INSERT INTO approval_history (workspace_id, approval_request_id, level, action, comment, actor_type, actor_user_id, actor_api_key_id, via, content_hash)
VALUES (@workspace_id, @approval_request_id, @level, @action, @comment, @actor_type, sqlc.narg(actor_user_id), sqlc.narg(actor_api_key_id), @via, @content_hash)
RETURNING *;

-- name: ListApprovalHistoryForPost :many
SELECT h.*, u.display_name AS actor_name FROM approval_history h JOIN approval_requests r ON r.id = h.approval_request_id LEFT JOIN users u ON u.id = h.actor_user_id
WHERE r.post_id = $1 ORDER BY h.created_at;

-- name: ApprovalActorsForRequest :many
SELECT actor_user_id, actor_api_key_id, level FROM approval_history WHERE approval_request_id = $1 AND action IN ('approved', 'auto_approved');
