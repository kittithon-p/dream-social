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

-- Accounts (not deleted) whose tokens belong to a row.
-- name: CountAccountsByApp :many
SELECT c.platform_app_id::uuid AS app_id, count(*) AS n FROM social_credentials c JOIN social_accounts a ON a.id = c.social_account_id
WHERE a.deleted_at IS NULL AND c.platform_app_id = ANY(@app_ids::uuid[]) GROUP BY c.platform_app_id;

-- Accounts that still live on the environment's keys (NULL workspace = every workspace).
-- name: CountEnvironmentAccounts :one
SELECT count(*) FROM social_credentials c JOIN social_accounts a ON a.id = c.social_account_id
WHERE a.deleted_at IS NULL AND c.platform_app_id IS NULL AND a.provider = ANY(@providers::text[])
  AND (sqlc.narg(workspace_id)::uuid IS NULL OR a.workspace_id = sqlc.narg(workspace_id)::uuid);

-- The operator entered the app the environment already names: its accounts move to the row, so that they keep working
-- when the variables are removed.
-- name: AdoptEnvironmentAccounts :execrows
UPDATE social_credentials c SET platform_app_id = @app_id::uuid FROM social_accounts a
WHERE a.id = c.social_account_id AND c.platform_app_id IS NULL AND a.provider = ANY(@providers::text[]);

-- Retired rows nothing points to are removed with their secret, a day after (a connection under way may name them).
-- name: PurgeUnusedPlatformApps :exec
DELETE FROM platform_apps p WHERE p.retired_at < now() - interval '1 day'
  AND NOT EXISTS (SELECT 1 FROM social_credentials c WHERE c.platform_app_id = p.id);

-- name: SetPlatformAppApprovals :exec
UPDATE platform_apps SET tiktok_audited = @tiktok_audited, youtube_analytics_approved = @youtube_analytics_approved WHERE id = @id;

-- TikTok's audit belongs to the app: its accounts carry what the app has.
-- name: SetTikTokAuditedOfApp :exec
UPDATE social_accounts a SET capability_flags = a.capability_flags || jsonb_build_object('tiktok.direct_post_audited', @audited::boolean)
FROM social_credentials c WHERE c.social_account_id = a.id AND c.platform_app_id = @app_id::uuid AND a.provider = 'tiktok';

-- YouTube accounts whose app has no approval for derived metrics (the environment's approval covers its own).
-- name: CountYouTubeWithoutApproval :one
-- Disconnected accounts count too: their numbers stay. Without a credential the environment's approval applies.
SELECT count(*) FROM social_accounts a LEFT JOIN social_credentials c ON c.social_account_id = a.id LEFT JOIN platform_apps p ON p.id = c.platform_app_id
WHERE a.workspace_id = @workspace_id AND a.provider = 'youtube'
  AND NOT COALESCE(p.youtube_analytics_approved, @environment_approved::boolean);

-- Keys entered again for a row whose keys were removed: its accounts have good tokens and are tried again.
-- name: ReviveAccountsOfApp :execrows
UPDATE social_accounts a SET status = 'active', last_error_code = NULL, next_health_check_at = now() FROM social_credentials c
WHERE c.social_account_id = a.id AND c.platform_app_id = @app_id::uuid AND a.status = 'needs_reconnect' AND a.last_error_code = 'app_unusable';

-- Accounts of one platform with the app of their tokens, for matching at connect time.
-- name: ListAccountsWithApp :many
SELECT a.id, a.brand_id, a.external_account_id, a.display_name, a.username, c.platform_app_id AS app_id FROM social_accounts a
LEFT JOIN social_credentials c ON c.social_account_id = a.id
WHERE a.workspace_id = @workspace_id AND a.provider = @provider AND a.deleted_at IS NULL ORDER BY a.created_at;

-- name: SetAccountExternalID :exec
UPDATE social_accounts SET external_account_id = @external_account_id WHERE id = @id;

-- name: SetAccountTikTokAudited :exec
UPDATE social_accounts SET capability_flags = capability_flags || jsonb_build_object('tiktok.direct_post_audited', @audited::boolean) WHERE id = @id;

-- What the account list says about each account's app.
-- name: ListAccountApps :many
SELECT c.social_account_id, c.platform_app_id AS app_id, p.workspace_id AS app_workspace_id,
  COALESCE(p.retired_at IS NOT NULL, false)::boolean AS retired, COALESCE(p.secret_enc IS NOT NULL, false)::boolean AS usable
FROM social_credentials c LEFT JOIN platform_apps p ON p.id = c.platform_app_id WHERE c.social_account_id = ANY(@account_ids::uuid[]);

-- name: SetAccountValidateOnly :exec
UPDATE social_accounts SET publish_mode = 'validate_only' WHERE id = @id;

-- name: CountTikTokAuditedOfApp :one
SELECT count(*) FROM social_accounts a JOIN social_credentials c ON c.social_account_id = a.id
WHERE c.platform_app_id = @app_id::uuid AND a.provider = 'tiktok' AND a.deleted_at IS NULL AND a.capability_flags->>'tiktok.direct_post_audited' = 'true';
