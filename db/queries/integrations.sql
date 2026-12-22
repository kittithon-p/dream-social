-- Queries owned by internal/integrations (Phase 4). Names are prefixed with Intg to stay unique across sqlc files.

-- name: IntgCreate :one
INSERT INTO integrations (id, workspace_id, brand_id, website_id, type, name, base_url, config, credentials_enc, webhook_secret_enc, status, next_poll_at, created_by)
VALUES (@id, @workspace_id, @brand_id, sqlc.narg(website_id), @type, @name, sqlc.narg(base_url), @config, sqlc.narg(credentials_enc),
  sqlc.narg(webhook_secret_enc), @status, sqlc.narg(next_poll_at), sqlc.narg(created_by))
RETURNING *;

-- name: IntgGet :one
SELECT * FROM integrations WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: IntgGetForUpdate :one
SELECT * FROM integrations WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: IntgGetByID :one
-- Inbound webhooks and workers only: the integration id is the capability, the workspace comes from the row.
SELECT * FROM integrations WHERE id = @id AND deleted_at IS NULL;

-- name: IntgList :many
SELECT * FROM integrations WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND (sqlc.narg(brand_id)::uuid IS NULL OR brand_id = sqlc.narg(brand_id)::uuid)
ORDER BY created_at DESC;

-- name: IntgUpdate :one
UPDATE integrations SET name = @name, base_url = sqlc.narg(base_url), config = @config, status = @status, website_id = sqlc.narg(website_id),
  credentials_enc = sqlc.narg(credentials_enc), webhook_secret_enc = sqlc.narg(webhook_secret_enc),
  webhook_secret_prev_enc = sqlc.narg(webhook_secret_prev_enc), next_poll_at = sqlc.narg(next_poll_at)
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL
RETURNING *;

-- name: IntgSoftDelete :execrows
UPDATE integrations SET deleted_at = now(), status = 'paused' WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: IntgListDuePolls :many
SELECT * FROM integrations
WHERE deleted_at IS NULL AND status IN ('active', 'error') AND type = ANY(@types::text[]) AND next_poll_at IS NOT NULL AND next_poll_at <= @now
ORDER BY next_poll_at LIMIT @row_limit;

-- name: IntgRecordPoll :exec
UPDATE integrations SET etag = sqlc.narg(etag), last_modified = sqlc.narg(last_modified), next_poll_at = @next_poll_at,
  last_synced_at = COALESCE(sqlc.narg(last_synced_at), last_synced_at), last_error = sqlc.narg(last_error), status = @status
WHERE id = @id AND deleted_at IS NULL;

-- name: IntgInsertInboundDelivery :one
INSERT INTO webhook_deliveries (workspace_id, direction, integration_id, event, dedupe_key, signature_valid, payload_hash, payload, status, error)
VALUES (@workspace_id, 'inbound', @integration_id, @event, @dedupe_key, @signature_valid, @payload_hash, sqlc.narg(payload), @status, sqlc.narg(error))
ON CONFLICT (integration_id, dedupe_key) WHERE direction = 'inbound' DO NOTHING
RETURNING id;

-- name: IntgGetDelivery :one
SELECT * FROM webhook_deliveries WHERE id = @id;

-- name: IntgFinishDelivery :exec
UPDATE webhook_deliveries SET status = @status, error = sqlc.narg(error), processed_at = now(), attempts = attempts + 1 WHERE id = @id;

-- name: IntgInsertOutboundDelivery :one
INSERT INTO webhook_deliveries (workspace_id, direction, webhook_id, event, dedupe_key, payload_hash, payload, status, attempts, response_status, error, processed_at)
VALUES (@workspace_id, 'outbound', @webhook_id, @event, @dedupe_key, @payload_hash, sqlc.narg(payload), @status, 1, sqlc.narg(response_status), sqlc.narg(error), now())
ON CONFLICT (webhook_id, dedupe_key) WHERE direction = 'outbound' DO UPDATE
  SET status = EXCLUDED.status, attempts = webhook_deliveries.attempts + 1, response_status = EXCLUDED.response_status,
      error = EXCLUDED.error, processed_at = now()
RETURNING id, attempts;

-- name: IntgGetOutboundDeliveryStatus :one
SELECT status FROM webhook_deliveries WHERE webhook_id = @webhook_id AND dedupe_key = @dedupe_key AND direction = 'outbound';

-- name: IntgGetArticleByExternal :one
SELECT * FROM articles WHERE integration_id = @integration_id AND external_id = @external_id FOR UPDATE;

-- name: IntgGetArticleByURL :one
SELECT * FROM articles WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND url = @url FOR UPDATE;

-- name: IntgInsertArticle :one
INSERT INTO articles (workspace_id, brand_id, integration_id, external_id, url, title, excerpt, body_text, feature_image_url, tags, status,
  published_at, source_updated_at, content_hash)
VALUES (@workspace_id, @brand_id, sqlc.narg(integration_id), sqlc.narg(external_id), @url, @title, @excerpt, @body_text, sqlc.narg(feature_image_url),
  @tags::text[], @status, sqlc.narg(published_at), sqlc.narg(source_updated_at), @content_hash)
RETURNING *;

-- name: IntgUpdateArticle :one
UPDATE articles SET integration_id = sqlc.narg(integration_id), external_id = sqlc.narg(external_id), url = @url, title = @title, excerpt = @excerpt,
  body_text = @body_text, feature_image_url = sqlc.narg(feature_image_url), tags = @tags::text[], status = @status, published_at = sqlc.narg(published_at),
  source_updated_at = sqlc.narg(source_updated_at), content_hash = @content_hash, revision = @revision
WHERE id = @id
RETURNING *;

-- name: IntgSetArticleStatus :one
UPDATE articles SET status = @status, source_updated_at = COALESCE(sqlc.narg(source_updated_at), source_updated_at) WHERE id = @id RETURNING *;

-- name: IntgGetArticle :one
SELECT * FROM articles WHERE workspace_id = @workspace_id AND id = @id;

-- name: IntgListArticles :many
SELECT * FROM articles WHERE workspace_id = @workspace_id
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND (sqlc.narg(brand_id)::uuid IS NULL OR brand_id = sqlc.narg(brand_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(cursor_id)::uuid IS NULL OR id < sqlc.narg(cursor_id)::uuid)
ORDER BY id DESC LIMIT @row_limit;

-- name: IntgSetArticleSocialStatus :exec
UPDATE articles SET social_status = @social_status WHERE workspace_id = @workspace_id AND id = @id;

-- name: IntgCreateWebhook :one
INSERT INTO webhooks (id, workspace_id, brand_id, name, url, events, secret_enc, created_by)
VALUES (@id, @workspace_id, sqlc.narg(brand_id), @name, @url, @events::text[], @secret_enc, sqlc.narg(created_by))
RETURNING *;

-- name: IntgListWebhooks :many
SELECT * FROM webhooks WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
ORDER BY created_at DESC;

-- name: IntgGetWebhook :one
SELECT * FROM webhooks WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: IntgSoftDeleteWebhook :execrows
UPDATE webhooks SET deleted_at = now(), active = false WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: IntgRecordWebhookResult :exec
UPDATE webhooks SET failure_count = CASE WHEN @ok::boolean THEN 0 ELSE failure_count + 1 END WHERE id = @id;
