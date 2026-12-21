-- name: CreateSession :one
INSERT INTO sessions (user_id, token_hash, mfa_pending, auth_method, user_agent, ip, expires_at)
VALUES (@user_id, @token_hash, @mfa_pending, @auth_method, @user_agent, sqlc.narg(ip), @expires_at)
RETURNING *;

-- name: GetActiveSessionByTokenHash :one
SELECT s.*, u.status AS user_status, u.email AS user_email, u.display_name AS user_display_name, u.locale AS user_locale,
  u.timezone AS user_timezone, u.is_super_admin AS user_is_super_admin
FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now() AND u.deleted_at IS NULL;

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = now() WHERE id = $1;

-- name: CompleteSessionMFA :exec
UPDATE sessions SET mfa_pending = false, token_hash = @token_hash, expires_at = @expires_at WHERE id = @id AND revoked_at IS NULL;

-- name: RevokeSession :execrows
UPDATE sessions SET revoked_at = now(), revoked_reason = @reason WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL;

-- name: RevokeUserSessions :execrows
UPDATE sessions SET revoked_at = now(), revoked_reason = @reason
WHERE user_id = @user_id AND revoked_at IS NULL AND id <> COALESCE(sqlc.narg(except_id)::uuid, '00000000-0000-0000-0000-000000000000'::uuid);

-- name: ListUserSessions :many
SELECT * FROM sessions WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > now() AND NOT mfa_pending
ORDER BY last_seen_at DESC;

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at < @before OR (revoked_at IS NOT NULL AND revoked_at < @before);

-- name: CreatePasswordResetToken :one
INSERT INTO password_reset_tokens (user_id, token_hash, requested_ip, expires_at) VALUES (@user_id, @token_hash, sqlc.narg(requested_ip), @expires_at) RETURNING *;

-- name: ConsumePasswordResetToken :one
UPDATE password_reset_tokens SET used_at = now()
WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
RETURNING *;

-- name: InvalidateUserResetTokens :exec
UPDATE password_reset_tokens SET used_at = now() WHERE user_id = $1 AND used_at IS NULL;

-- name: DeleteExpiredResetTokens :execrows
DELETE FROM password_reset_tokens WHERE expires_at < $1;
