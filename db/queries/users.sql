-- name: CreateUser :one
INSERT INTO users (email, password_hash, display_name, locale, timezone, is_super_admin, email_verified_at, password_changed_at)
VALUES (@email, sqlc.narg(password_hash), @display_name, @locale, @timezone, @is_super_admin, sqlc.narg(email_verified_at), sqlc.narg(password_changed_at))
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1 AND deleted_at IS NULL;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1 AND deleted_at IS NULL;

-- name: CountUsers :one
SELECT count(*) FROM users WHERE deleted_at IS NULL;

-- name: UpdateUserProfile :one
UPDATE users SET display_name = @display_name, locale = @locale, timezone = @timezone
WHERE id = @id AND deleted_at IS NULL RETURNING *;

-- name: UpdateUserPassword :exec
UPDATE users SET password_hash = @password_hash, password_changed_at = now() WHERE id = @id;

-- RehashUserPassword upgrades hash parameters without counting as a password change.
-- name: RehashUserPassword :exec
UPDATE users SET password_hash = @password_hash WHERE id = @id;

-- name: TouchUserLogin :exec
UPDATE users SET last_login_at = now() WHERE id = $1;

-- name: MarkUserEmailVerified :exec
UPDATE users SET email_verified_at = COALESCE(email_verified_at, now()) WHERE id = $1;

-- name: SetUserTOTPSecret :exec
UPDATE users SET totp_secret_enc = @totp_secret_enc, totp_enabled_at = NULL, totp_last_step = 0 WHERE id = @id;

-- name: EnableUserTOTP :exec
UPDATE users SET totp_enabled_at = now(), totp_last_step = @totp_last_step WHERE id = @id AND totp_secret_enc IS NOT NULL;

-- name: DisableUserTOTP :exec
UPDATE users SET totp_secret_enc = NULL, totp_enabled_at = NULL, totp_last_step = 0 WHERE id = $1;

-- AdvanceTOTPStep is the replay guard: it only succeeds when the step is newer than the last accepted one.
-- name: AdvanceTOTPStep :execrows
UPDATE users SET totp_last_step = @step WHERE id = @id AND totp_last_step < @step;

-- name: DeleteRecoveryCodes :exec
DELETE FROM user_recovery_codes WHERE user_id = $1;

-- name: InsertRecoveryCode :exec
INSERT INTO user_recovery_codes (user_id, code_hash) VALUES ($1, $2);

-- RecoveryCodesMadeAt is read from the codes themselves, so that it is right whoever replaced them.
-- name: RecoveryCodesMadeAt :one
SELECT created_at FROM user_recovery_codes WHERE user_id = $1 AND used_at IS NULL ORDER BY created_at DESC LIMIT 1;

-- name: ListUnusedRecoveryCodes :many
SELECT id, code_hash FROM user_recovery_codes WHERE user_id = $1 AND used_at IS NULL;

-- name: MarkRecoveryCodeUsed :execrows
UPDATE user_recovery_codes SET used_at = now() WHERE id = $1 AND used_at IS NULL;

-- name: CountUnusedRecoveryCodes :one
SELECT count(*) FROM user_recovery_codes WHERE user_id = $1 AND used_at IS NULL;

-- name: GetOAuthIdentity :one
SELECT * FROM oauth_identities WHERE provider = $1 AND subject = $2;

-- name: CreateOAuthIdentity :one
INSERT INTO oauth_identities (user_id, provider, subject, email) VALUES ($1, $2, $3, $4) RETURNING *;
