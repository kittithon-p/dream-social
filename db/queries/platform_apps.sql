-- Platform app keys (internal/platformapps).

-- name: GetPlatformApp :one
SELECT * FROM platform_apps WHERE id = @id;

-- The row in force for a scope (NULL = the installation).
-- name: ActivePlatformApp :one
SELECT * FROM platform_apps WHERE workspace_id IS NOT DISTINCT FROM sqlc.narg(workspace_id) AND family = @family AND retired_at IS NULL;

-- name: PlatformAppByClient :one
SELECT * FROM platform_apps WHERE workspace_id IS NOT DISTINCT FROM sqlc.narg(workspace_id) AND family = @family AND client_id = @client_id FOR UPDATE;

-- name: ListPlatformApps :many
SELECT * FROM platform_apps WHERE workspace_id IS NOT DISTINCT FROM sqlc.narg(workspace_id) ORDER BY family, created_at;

-- One writer per scope and family at a time.
-- name: LockPlatformAppScope :exec
SELECT pg_advisory_xact_lock(hashtextextended('platform_app:' || @scope::text || ':' || @family::text, 0));

-- name: InsertPlatformApp :one
INSERT INTO platform_apps (id, workspace_id, family, client_id, secret_enc, version, config_id, created_by)
VALUES (@id, sqlc.narg(workspace_id), @family, @client_id, @secret_enc, @version, @config_id, sqlc.narg(created_by)) RETURNING *;

-- name: UpdatePlatformApp :one
UPDATE platform_apps SET secret_enc = COALESCE(sqlc.narg(secret_enc), secret_enc),
  secret_set_at = CASE WHEN sqlc.narg(secret_enc)::text IS NULL THEN secret_set_at ELSE now() END,
  version = @version, config_id = @config_id, retired_at = NULL WHERE id = @id RETURNING *;

-- name: RetirePlatformApp :exec
UPDATE platform_apps SET retired_at = now() WHERE id = @id AND retired_at IS NULL;

-- Removing the keys for good: retired, and the secret is gone.
-- name: WipePlatformAppSecret :exec
UPDATE platform_apps SET secret_enc = NULL, retired_at = COALESCE(retired_at, now()) WHERE id = @id;

-- The row an account may use: the installation's or its own workspace's, of the right family.
-- name: GetPlatformAppFor :one
SELECT * FROM platform_apps WHERE id = @id AND family = @family AND (workspace_id IS NULL OR workspace_id = sqlc.narg(workspace_id));

-- name: ListAccountsOfApp :many
SELECT a.id, a.workspace_id, a.brand_id, a.display_name, a.status FROM social_accounts a
JOIN social_credentials c ON c.social_account_id = a.id
WHERE c.platform_app_id = @app_id::uuid AND a.deleted_at IS NULL;
