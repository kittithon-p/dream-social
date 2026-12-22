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

-- name: DeleteExpiredOAuthCodes :execrows
DELETE FROM oauth_authorization_codes WHERE expires_at < $1;

-- name: CreateOAuthToken :one
INSERT INTO oauth_tokens (family_id, client_id, user_id, workspace_id, brand_ids, scopes, resource, access_hash, refresh_hash, access_expires_at, refresh_expires_at)
VALUES (@family_id, @client_id, @user_id, @workspace_id, sqlc.narg(brand_ids), @scopes, @resource, @access_hash, @refresh_hash, @access_expires_at, sqlc.narg(refresh_expires_at))
RETURNING *;

-- name: GetOAuthTokenByAccessHash :one
SELECT t.*, c.client_name, c.created_via AS client_created_via FROM oauth_tokens t JOIN oauth_clients c ON c.client_id = t.client_id
WHERE t.access_hash = $1 AND c.disabled_at IS NULL;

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

-- name: DeleteExpiredOAuthTokens :execrows
DELETE FROM oauth_tokens WHERE COALESCE(refresh_expires_at, access_expires_at) < $1;

-- name: InsertMCPPostOrigin :exec
INSERT INTO mcp_post_origins (post_id, workspace_id, oauth_client_id, user_id, tool) VALUES (@post_id, @workspace_id, @oauth_client_id, sqlc.narg(user_id), @tool)
ON CONFLICT (post_id) DO NOTHING;

-- name: GetMCPPostOrigin :one
SELECT * FROM mcp_post_origins WHERE workspace_id = $1 AND post_id = $2;

-- name: CompleteIdempotencyKeyForScope :exec
UPDATE idempotency_keys SET state = 'completed', status_code = @status_code, response_body = @response_body WHERE scope = @scope AND key = @key;
