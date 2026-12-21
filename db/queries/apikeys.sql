-- name: CreateAPIKey :one
INSERT INTO api_keys (workspace_id, name, prefix, secret_hash, scopes, brand_ids, is_ai_agent, created_by, expires_at)
VALUES (@workspace_id, @name, @prefix, @secret_hash, @scopes, sqlc.narg(brand_ids), @is_ai_agent, @created_by, sqlc.narg(expires_at))
RETURNING *;

-- name: GetActiveAPIKeyByPrefix :one
SELECT * FROM api_keys WHERE prefix = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now());

-- name: ListAPIKeys :many
SELECT * FROM api_keys WHERE workspace_id = $1 ORDER BY created_at DESC;

-- name: RevokeAPIKey :execrows
UPDATE api_keys SET revoked_at = now() WHERE workspace_id = $1 AND id = $2 AND revoked_at IS NULL;

-- name: TouchAPIKey :exec
UPDATE api_keys SET last_used_at = now() WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');
