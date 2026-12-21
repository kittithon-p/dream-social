-- name: ListPermissions :many
SELECT * FROM permissions ORDER BY category, key;

-- name: ListRolePermissionKeys :many
SELECT permission_key FROM role_permissions WHERE role_id = $1 ORDER BY permission_key;

-- name: ListRolesForWorkspace :many
SELECT r.*, COALESCE(array_agg(rp.permission_key ORDER BY rp.permission_key) FILTER (WHERE rp.permission_key IS NOT NULL), '{}')::text[] AS permission_keys
FROM roles r LEFT JOIN role_permissions rp ON rp.role_id = r.id
WHERE r.workspace_id IS NULL OR r.workspace_id = $1
GROUP BY r.id ORDER BY r.is_system DESC, r.created_at;

-- name: GetRoleForWorkspace :one
SELECT * FROM roles WHERE id = $1 AND (workspace_id IS NULL OR workspace_id = $2);

-- name: GetSystemRoleByKey :one
SELECT * FROM roles WHERE workspace_id IS NULL AND key = $1;

-- name: CreateRole :one
INSERT INTO roles (workspace_id, key, name, description, is_system) VALUES (@workspace_id, @key, @name, @description, false) RETURNING *;

-- name: UpdateRole :one
UPDATE roles SET name = @name, description = @description WHERE id = @id AND workspace_id = @workspace_id AND NOT is_system RETURNING *;

-- name: DeleteRole :execrows
DELETE FROM roles WHERE id = $1 AND workspace_id = $2 AND NOT is_system;

-- name: CountRoleMembers :one
SELECT count(*) FROM workspace_members WHERE role_id = $1;

-- name: ClearRolePermissions :exec
DELETE FROM role_permissions WHERE role_id = $1;

-- name: AddRolePermission :exec
INSERT INTO role_permissions (role_id, permission_key) VALUES ($1, $2);
