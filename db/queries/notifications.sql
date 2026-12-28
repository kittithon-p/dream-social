-- name: CreateNotification :exec
INSERT INTO notifications (workspace_id, user_id, brand_id, type, severity, title, body, link_path, data)
VALUES (@workspace_id, @user_id, sqlc.narg(brand_id), @type, @severity, @title, @body, sqlc.narg(link_path), @data);

-- name: ListNotifications :many
SELECT * FROM notifications WHERE workspace_id = @workspace_id AND user_id = @user_id
  AND (NOT @unread_only::boolean OR read_at IS NULL) ORDER BY created_at DESC LIMIT 100;

-- name: MarkNotificationsRead :execrows
UPDATE notifications SET read_at = now() WHERE 'in_app' = ANY(channels) AND workspace_id = @workspace_id AND user_id = @user_id AND read_at IS NULL
  AND (sqlc.narg(ids)::uuid[] IS NULL OR id = ANY(sqlc.narg(ids)::uuid[]));

-- name: CountUnreadNotifications :one
SELECT count(*) FROM notifications WHERE workspace_id = $1 AND user_id = $2 AND read_at IS NULL;

-- name: MembersWithPermission :many
-- A disabled or deleted user keeps the membership, but nothing happens in their name and nobody writes to them.
SELECT DISTINCT m.user_id FROM workspace_members m JOIN role_permissions rp ON rp.role_id = m.role_id
  JOIN users u ON u.id = m.user_id AND u.status = 'active' AND u.deleted_at IS NULL
WHERE m.workspace_id = @workspace_id AND m.status = 'active' AND rp.permission_key = @permission_key
  AND (m.all_brands OR EXISTS (SELECT 1 FROM workspace_member_brands b WHERE b.member_id = m.id AND b.brand_id = @brand_id));

-- name: DeleteNotificationsBefore :execrows
DELETE FROM notifications WHERE created_at < $1;
