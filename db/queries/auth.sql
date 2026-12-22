-- name: CreatePendingSignup :exec
INSERT INTO pending_signups (email, token_hash, expires_at) VALUES (@email, @token_hash, @expires_at);

-- Deleting and returning in one statement makes the token single use, also between two requests at the same moment.
-- name: ConsumePendingSignup :one
DELETE FROM pending_signups WHERE token_hash = $1 AND expires_at > now() RETURNING email;

-- name: DeletePendingSignups :exec
DELETE FROM pending_signups WHERE email = $1;

-- name: DeleteExpiredPendingSignups :execrows
DELETE FROM pending_signups WHERE expires_at < $1;

-- name: RevokeAPIKeysCreatedBy :execrows
UPDATE api_keys SET revoked_at = now() WHERE created_by = $1 AND revoked_at IS NULL;

-- name: GetPendingSignup :one
SELECT email FROM pending_signups WHERE token_hash = $1 AND expires_at > now();

-- name: ListLiveAPIKeysCreatedBy :many
SELECT k.id, k.name, k.prefix, k.created_at, k.last_used_at, k.expires_at, w.name AS workspace_name
FROM api_keys k JOIN workspaces w ON w.id = k.workspace_id
WHERE k.created_by = $1 AND k.revoked_at IS NULL AND (k.expires_at IS NULL OR k.expires_at > now())
ORDER BY w.name, k.created_at;

-- name: RevokeAPIKeysOfCreator :many
UPDATE api_keys SET revoked_at = now() WHERE created_by = @created_by AND id = ANY(@ids::uuid[]) AND revoked_at IS NULL
RETURNING id, workspace_id;
