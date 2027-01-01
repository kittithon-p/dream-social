-- name: CreateSocialAccount :one
INSERT INTO social_accounts (workspace_id, brand_id, provider, external_account_id, instance_url, display_name, username, avatar_url, account_type, publish_mode, capability_flags, connected_by, network_account_id)
VALUES (@workspace_id, @brand_id, @provider, @external_account_id, sqlc.narg(instance_url), @display_name, sqlc.narg(username), sqlc.narg(avatar_url), sqlc.narg(account_type), @publish_mode, @capability_flags, sqlc.narg(connected_by), sqlc.narg(network_account_id))
RETURNING *;

-- name: GetSocialAccount :one
SELECT * FROM social_accounts WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: GetSocialAccountByID :one
SELECT * FROM social_accounts WHERE id = $1 AND deleted_at IS NULL;

-- name: ListSocialAccounts :many
SELECT * FROM social_accounts WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND (sqlc.narg(brand_id)::uuid IS NULL OR brand_id = sqlc.narg(brand_id)::uuid)
ORDER BY brand_id, provider, display_name;

-- name: UpdateSocialAccountStatus :exec
UPDATE social_accounts SET status = @status, last_error_code = sqlc.narg(last_error_code), rate_limited_until = sqlc.narg(rate_limited_until),
  last_validated_at = COALESCE(sqlc.narg(last_validated_at), last_validated_at)
WHERE id = @id;

-- name: UpdateSocialAccountSettings :one
UPDATE social_accounts SET display_name = @display_name, publish_mode = @publish_mode, timezone = sqlc.narg(timezone), capability_flags = @capability_flags
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL RETURNING *;

-- name: SoftDeleteSocialAccount :execrows
UPDATE social_accounts SET deleted_at = now(), status = 'disabled' WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: UpsertSocialCredential :exec
INSERT INTO social_credentials (workspace_id, social_account_id, auth_type, access_token_enc, refresh_token_enc, extra_enc, scopes, expires_at, refresh_expires_at, last_refreshed_at, platform_app_id)
VALUES (@workspace_id, @social_account_id, @auth_type, sqlc.narg(access_token_enc), sqlc.narg(refresh_token_enc), sqlc.narg(extra_enc), @scopes, sqlc.narg(expires_at), sqlc.narg(refresh_expires_at), now(), sqlc.narg(platform_app_id))
ON CONFLICT (social_account_id) DO UPDATE SET auth_type = EXCLUDED.auth_type, access_token_enc = EXCLUDED.access_token_enc,
  refresh_token_enc = EXCLUDED.refresh_token_enc, extra_enc = EXCLUDED.extra_enc, scopes = EXCLUDED.scopes, expires_at = EXCLUDED.expires_at,
  refresh_expires_at = EXCLUDED.refresh_expires_at, last_refreshed_at = now(), refresh_failures = 0, platform_app_id = EXCLUDED.platform_app_id;

-- Marks a token the platform rejected as expired. Nothing was renewed, so the record of the renewals stays.
-- name: ExpireSocialCredential :exec
UPDATE social_credentials SET expires_at = now() WHERE social_account_id = @social_account_id;

-- name: GetSocialCredential :one
SELECT * FROM social_credentials WHERE social_account_id = $1;

-- Locks the credential row so only one worker refreshes a rotating refresh token at a time.
-- name: LockSocialCredential :one
SELECT * FROM social_credentials WHERE social_account_id = $1 FOR UPDATE;

-- name: RecordCredentialRefreshFailure :exec
UPDATE social_credentials SET refresh_failures = refresh_failures + 1 WHERE social_account_id = $1;

-- name: ListExpiringCredentials :many
SELECT c.*, a.brand_id, a.provider, a.display_name FROM social_credentials c JOIN social_accounts a ON a.id = c.social_account_id
WHERE (c.expires_at < @before OR c.refresh_expires_at < @before) AND a.deleted_at IS NULL AND a.status <> 'disabled'
ORDER BY c.expires_at LIMIT @row_limit;

-- AcquireAccountLease takes (or steals an expired) per-account publishing lease and bumps the fencing token.
-- name: AcquireAccountLease :one
INSERT INTO social_account_locks (social_account_id, holder, fencing_token, lease_until) VALUES (@social_account_id, @holder, 1, now() + make_interval(secs => @lease_seconds::float8))
ON CONFLICT (social_account_id) DO UPDATE SET holder = EXCLUDED.holder, fencing_token = social_account_locks.fencing_token + 1,
  lease_until = EXCLUDED.lease_until, acquired_at = now()
WHERE social_account_locks.lease_until < now() OR social_account_locks.holder = EXCLUDED.holder
RETURNING fencing_token;

-- name: ReleaseAccountLease :exec
UPDATE social_account_locks SET lease_until = now() WHERE social_account_id = @social_account_id AND holder = @holder AND fencing_token = @fencing_token;

-- name: CurrentFencingToken :one
SELECT fencing_token FROM social_account_locks WHERE social_account_id = $1;

-- RenewAccountLease extends a per-account publishing lease without bumping the fencing token.
-- name: RenewAccountLease :execrows
UPDATE social_account_locks SET lease_until = now() + make_interval(secs => @lease_seconds::float8)
WHERE social_account_id = @social_account_id AND holder = @holder AND fencing_token = @fencing_token;
