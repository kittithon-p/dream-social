-- OAuth 2.1 authorization server for MCP clients (internal/oauthserver) and MCP bookkeeping (internal/mcpserver).

-- name: GetOAuthClient :one
SELECT * FROM oauth_clients WHERE client_id = $1 AND disabled_at IS NULL;

-- name: CreateOAuthClient :one
INSERT INTO oauth_clients (client_id, client_name, redirect_uris, metadata_url, created_via, client_uri, logo_uri, metadata, metadata_expires_at, registration_ip)
VALUES (@client_id, @client_name, @redirect_uris, sqlc.narg(metadata_url), @created_via, sqlc.narg(client_uri), sqlc.narg(logo_uri), @metadata, sqlc.narg(metadata_expires_at), sqlc.narg(registration_ip))
RETURNING *;

-- name: UpsertCIMDClient :one
INSERT INTO oauth_clients (client_id, client_name, redirect_uris, metadata_url, created_via, client_uri, logo_uri, metadata, metadata_expires_at)
VALUES (@client_id, @client_name, @redirect_uris, @client_id, 'cimd', sqlc.narg(client_uri), sqlc.narg(logo_uri), @metadata, @metadata_expires_at)
ON CONFLICT (client_id) DO UPDATE SET client_name = EXCLUDED.client_name, redirect_uris = EXCLUDED.redirect_uris, client_uri = EXCLUDED.client_uri,
  logo_uri = EXCLUDED.logo_uri, metadata = EXCLUDED.metadata, metadata_expires_at = EXCLUDED.metadata_expires_at, updated_at = now()
WHERE oauth_clients.created_via = 'cimd'
RETURNING *;

-- name: CreateOAuthCode :one
INSERT INTO oauth_authorization_codes (code_hash, client_id, user_id, workspace_id, brand_ids, scopes, resource, redirect_uri, code_challenge, code_challenge_method, expires_at)
VALUES (@code_hash, @client_id, @user_id, @workspace_id, sqlc.narg(brand_ids), @scopes, @resource, @redirect_uri, @code_challenge, 'S256', @expires_at)
RETURNING *;

-- name: GetOAuthCodeForUpdate :one
SELECT * FROM oauth_authorization_codes WHERE code_hash = $1 FOR UPDATE;

-- name: RedeemOAuthCode :exec
UPDATE oauth_authorization_codes SET used_at = now(), token_family_id = @token_family_id WHERE id = @id;

-- name: CreateOAuthToken :one
INSERT INTO oauth_tokens (family_id, client_id, user_id, workspace_id, brand_ids, scopes, resource, access_hash, refresh_hash, access_expires_at, refresh_expires_at, grant_scopes, grant_expires_at)
VALUES (@family_id, @client_id, @user_id, @workspace_id, sqlc.narg(brand_ids), @scopes, @resource, @access_hash, @refresh_hash, @access_expires_at, sqlc.narg(refresh_expires_at), @grant_scopes, @grant_expires_at)
RETURNING *;

-- name: GetOAuthTokenByAccessHash :one
SELECT t.*, c.client_name, c.created_via AS client_created_via FROM oauth_tokens t JOIN oauth_clients c ON c.client_id = t.client_id
WHERE t.access_hash = $1 AND c.disabled_at IS NULL;

-- name: LockOAuthUser :exec
-- Every issue, rotation and revocation of one user's credentials holds this lock. Without it a revocation running
-- beside a rotation would not see the freshly inserted row. Take it before any oauth_* row lock.
SELECT pg_advisory_xact_lock(hashtextextended('oauth-user:' || sqlc.arg(user_id)::uuid::text, 0));

-- name: GetOAuthCode :one
SELECT * FROM oauth_authorization_codes WHERE code_hash = $1;

-- name: RevokeOAuthTokensForUser :execrows
UPDATE oauth_tokens SET revoked_at = now(), revoked_reason = @reason WHERE user_id = @user_id AND revoked_at IS NULL
  AND (sqlc.narg(workspace_id)::uuid IS NULL OR workspace_id = sqlc.narg(workspace_id)::uuid);

-- name: DeletePendingOAuthCodesForUser :execrows
DELETE FROM oauth_authorization_codes WHERE user_id = @user_id AND used_at IS NULL
  AND (sqlc.narg(workspace_id)::uuid IS NULL OR workspace_id = sqlc.narg(workspace_id)::uuid);

-- name: GetOAuthTokenByRefreshHash :one
SELECT * FROM oauth_tokens WHERE refresh_hash = $1;

-- name: GetOAuthTokenByRefreshHashForUpdate :one
SELECT * FROM oauth_tokens WHERE refresh_hash = $1 FOR UPDATE;

-- name: MarkOAuthTokenRotated :execrows
UPDATE oauth_tokens SET rotated_at = now() WHERE id = $1 AND rotated_at IS NULL AND revoked_at IS NULL;

-- name: RevokeOAuthTokenFamily :execrows
UPDATE oauth_tokens SET revoked_at = now(), revoked_reason = @reason WHERE family_id = @family_id AND revoked_at IS NULL;

-- name: TouchOAuthToken :exec
UPDATE oauth_tokens SET last_used_at = now() WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');

-- name: ListActiveOAuthGrants :many
SELECT DISTINCT ON (t.family_id) t.family_id, t.client_id, c.client_name, t.workspace_id, t.brand_ids, t.scopes, t.created_at, t.last_used_at, t.refresh_expires_at
FROM oauth_tokens t JOIN oauth_clients c ON c.client_id = t.client_id
WHERE t.user_id = $1 AND t.revoked_at IS NULL AND t.rotated_at IS NULL AND (t.refresh_expires_at IS NULL OR t.refresh_expires_at > now())
ORDER BY t.family_id, t.created_at DESC;

-- name: RevokeOAuthGrantForUser :execrows
UPDATE oauth_tokens SET revoked_at = now(), revoked_reason = 'user_revoked' WHERE user_id = @user_id AND family_id = @family_id AND revoked_at IS NULL;

-- name: InsertMCPPostOrigin :exec
INSERT INTO mcp_post_origins (post_id, workspace_id, oauth_client_id, user_id, tool) VALUES (@post_id, @workspace_id, @oauth_client_id, sqlc.narg(user_id), @tool)
ON CONFLICT (post_id) DO NOTHING;

-- name: GetMCPPostOrigin :one
SELECT * FROM mcp_post_origins WHERE workspace_id = $1 AND post_id = $2;

-- name: CompleteIdempotencyKeyForScope :exec
UPDATE idempotency_keys SET state = 'completed', status_code = @status_code, response_body = @response_body WHERE scope = @scope AND key = @key;

-- name: IsSessionActive :one
SELECT EXISTS (SELECT 1 FROM sessions WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL AND expires_at > now() AND NOT mfa_pending);

-- name: DeleteExpiredOAuthCodes :execrows
DELETE FROM oauth_authorization_codes WHERE expires_at < sqlc.arg(cutoff);

-- name: DeleteDeadOAuthTokenFamilies :execrows
-- Deletes whole families only: rotated rows of a live family are what reuse detection matches against.
DELETE FROM oauth_tokens t WHERE NOT EXISTS (
  SELECT 1 FROM oauth_tokens l WHERE l.family_id = t.family_id
    AND COALESCE(l.revoked_at, l.refresh_expires_at, l.access_expires_at) >= sqlc.arg(cutoff)::timestamptz);

-- name: MarkOAuthClientUsed :exec
UPDATE oauth_clients SET used_at = now() WHERE client_id = $1;

-- name: DeleteUnusedOAuthClients :execrows
DELETE FROM oauth_clients c WHERE c.used_at IS NULL AND c.created_via <> 'static' AND c.created_at < @before
  AND NOT EXISTS (SELECT 1 FROM oauth_authorization_codes a WHERE a.client_id = c.client_id)
  AND NOT EXISTS (SELECT 1 FROM oauth_tokens t WHERE t.client_id = c.client_id);
