-- name: CreateWorkspace :one
-- ON CONFLICT DO NOTHING (no row returned) lets callers retry another slug without aborting their transaction.
INSERT INTO workspaces (name, slug, timezone, locale, currency, created_by) VALUES (@name, @slug, @timezone, @locale, @currency, sqlc.narg(created_by))
ON CONFLICT (slug) WHERE deleted_at IS NULL DO NOTHING
RETURNING *;

-- name: GetWorkspace :one
SELECT * FROM workspaces WHERE id = $1 AND deleted_at IS NULL;

-- name: ListWorkspacesForUser :many
SELECT w.*, r.key AS role_key, r.name AS role_name FROM workspaces w
JOIN workspace_members m ON m.workspace_id = w.id AND m.status = 'active'
JOIN roles r ON r.id = m.role_id
WHERE m.user_id = $1 AND w.deleted_at IS NULL ORDER BY w.created_at;

-- name: ListAllWorkspaces :many
SELECT * FROM workspaces WHERE deleted_at IS NULL ORDER BY created_at;

-- name: UpdateWorkspace :one
UPDATE workspaces SET name = @name, timezone = @timezone, locale = @locale, currency = @currency
WHERE id = @id AND deleted_at IS NULL RETURNING *;

-- name: GetMembership :one
SELECT m.*, r.key AS role_key, r.name AS role_name FROM workspace_members m JOIN roles r ON r.id = m.role_id
WHERE m.workspace_id = $1 AND m.user_id = $2;

-- name: GetMember :one
SELECT m.*, r.key AS role_key, r.name AS role_name, u.email, u.display_name FROM workspace_members m
JOIN roles r ON r.id = m.role_id JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = $1 AND m.id = $2;

-- name: ListMembers :many
SELECT m.*, r.key AS role_key, r.name AS role_name, u.email, u.display_name, u.totp_enabled_at, u.last_login_at,
  COALESCE((SELECT array_agg(b.brand_id ORDER BY b.brand_id) FROM workspace_member_brands b WHERE b.member_id = m.id), '{}')::uuid[] AS brand_ids
FROM workspace_members m
JOIN roles r ON r.id = m.role_id JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = $1 AND u.deleted_at IS NULL ORDER BY m.created_at;

-- name: AddMember :one
INSERT INTO workspace_members (workspace_id, user_id, role_id, all_brands, invited_by) VALUES (@workspace_id, @user_id, @role_id, @all_brands, sqlc.narg(invited_by)) RETURNING *;

-- name: UpdateMember :one
UPDATE workspace_members SET role_id = @role_id, all_brands = @all_brands, status = @status WHERE workspace_id = @workspace_id AND id = @id RETURNING *;

-- LockMemberChanges makes updates and removals of the members of a workspace one at a time until the transaction ends: each
-- of them must see what the one before it did. Changes of custom roles take it too. Take it first, before the plan lock and
-- any row lock.
-- name: LockMemberChanges :exec
SELECT pg_advisory_xact_lock(hashtextextended('members:' || sqlc.arg(workspace_id)::uuid::text, 0));

-- LockActiveMembership holds an active membership until the transaction ends: removing or suspending the member waits
-- for it. No row means the person is not, or no longer, an active member.
-- name: LockActiveMembership :one
SELECT role_id FROM workspace_members WHERE workspace_id = @workspace_id AND user_id = @user_id AND status = 'active' FOR SHARE;

-- LockRolesShared keeps the permissions of these roles unchanged until the transaction ends: a change of one of them writes
-- its row first, and waits.
-- name: LockRolesShared :exec
SELECT id FROM roles WHERE id = ANY(@role_ids::uuid[]) ORDER BY id FOR SHARE;

-- LockRole holds a role that is about to be deleted: an invitation that gives it at the same moment either commits first and
-- is counted, or waits and does not find the role any more.
-- name: LockRole :exec
SELECT id FROM roles WHERE id = @id FOR UPDATE;

-- CountRoleInvitations counts the invitations that somebody can still accept and that give the role.
-- name: CountRoleInvitations :one
SELECT count(*) FROM invitations WHERE role_id = @role_id AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now();

-- name: RemoveMember :execrows
DELETE FROM workspace_members WHERE workspace_id = $1 AND id = $2;

-- name: CountOwners :one
SELECT count(*) FROM workspace_members m JOIN roles r ON r.id = m.role_id
WHERE m.workspace_id = $1 AND r.is_system AND r.key = 'owner' AND m.status = 'active';

-- name: ListMemberBrandIDs :many
SELECT brand_id FROM workspace_member_brands WHERE member_id = $1;

-- name: ClearMemberBrands :exec
DELETE FROM workspace_member_brands WHERE member_id = $1;

-- name: AddMemberBrand :exec
INSERT INTO workspace_member_brands (member_id, brand_id, workspace_id) VALUES ($1, $2, $3);

-- name: CreateInvitation :one
INSERT INTO invitations (workspace_id, email, role_id, all_brands, brand_ids, token_hash, invited_by, expires_at)
VALUES (@workspace_id, @email, @role_id, @all_brands, @brand_ids, @token_hash, sqlc.narg(invited_by), @expires_at) RETURNING *;

-- name: ListOpenInvitations :many
SELECT i.*, r.key AS role_key, r.name AS role_name FROM invitations i JOIN roles r ON r.id = i.role_id
WHERE i.workspace_id = $1 AND i.accepted_at IS NULL AND i.revoked_at IS NULL ORDER BY i.created_at DESC;

-- name: RevokeInvitation :execrows
UPDATE invitations SET revoked_at = now() WHERE workspace_id = $1 AND id = $2 AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: RevokeInvitationsBySender :many
UPDATE invitations SET revoked_at = now() WHERE workspace_id = @workspace_id AND invited_by = @user_id::uuid AND accepted_at IS NULL AND revoked_at IS NULL RETURNING id;

-- LockOpenInvitations returns the open invitations that a change of a member or of a role may have made too large: those
-- of the sender, those giving the role and those sent by its holders. The lock keeps them from being accepted meanwhile.
-- name: LockOpenInvitations :many
SELECT * FROM invitations i WHERE i.workspace_id = @workspace_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL
  AND (i.invited_by = sqlc.narg(sender_id)::uuid OR i.role_id = sqlc.narg(role_id)::uuid
    OR i.invited_by IN (SELECT m.user_id FROM workspace_members m WHERE m.workspace_id = @workspace_id AND m.role_id = sqlc.narg(role_id)::uuid))
ORDER BY i.id FOR UPDATE;

-- name: GetOpenInvitationByToken :one
SELECT * FROM invitations WHERE token_hash = $1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now() FOR UPDATE;

-- name: MarkInvitationAccepted :exec
UPDATE invitations SET accepted_at = now() WHERE id = $1;
