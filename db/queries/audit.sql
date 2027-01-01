-- name: InsertAuditLog :exec
INSERT INTO audit_logs (workspace_id, brand_id, actor_type, actor_user_id, actor_api_key_id, action, target_type, target_id, ip, user_agent, request_id, metadata)
VALUES (sqlc.narg(workspace_id), sqlc.narg(brand_id), @actor_type, sqlc.narg(actor_user_id), sqlc.narg(actor_api_key_id), @action, @target_type, @target_id, sqlc.narg(ip), @user_agent, @request_id, @metadata);

-- name: ListAuditLogs :many
SELECT a.*, u.email AS actor_email, u.display_name AS actor_name, k.name AS actor_key_name FROM audit_logs a
LEFT JOIN users u ON u.id = a.actor_user_id LEFT JOIN api_keys k ON k.id = a.actor_api_key_id
WHERE a.workspace_id = @workspace_id
  AND (sqlc.narg(action_prefix)::text IS NULL OR a.action LIKE sqlc.narg(action_prefix)::text || '%')
  AND (sqlc.narg(actor_user_id)::uuid IS NULL OR a.actor_user_id = sqlc.narg(actor_user_id)::uuid)
  -- A member restricted to some brands: filtered here so that a page is full and the next cursor leads on.
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR a.brand_id IS NULL OR a.brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND (sqlc.narg(cursor_id)::uuid IS NULL OR a.id < sqlc.narg(cursor_id)::uuid)
ORDER BY a.id DESC LIMIT @row_limit;

-- name: DeleteAuditLogsBefore :execrows
DELETE FROM audit_logs WHERE created_at < $1;
