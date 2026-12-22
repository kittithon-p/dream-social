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
  webhook_secret_prev_enc = sqlc.narg(webhook_secret_prev_enc),
  webhook_secret_prev_expires_at = sqlc.narg(webhook_secret_prev_expires_at), next_poll_at = sqlc.narg(next_poll_at)
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL
RETURNING *;

-- name: IntgSoftDelete :execrows
UPDATE integrations SET deleted_at = now(), status = 'paused' WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: IntgListDuePolls :many
SELECT * FROM integrations
WHERE deleted_at IS NULL AND status IN ('active', 'error') AND type = ANY(@types::text[]) AND next_poll_at IS NOT NULL AND next_poll_at <= @now
ORDER BY next_poll_at LIMIT @row_limit;

-- name: IntgRecordPoll :execrows
-- Matches nothing when a person paused the source or changed its settings while it was being polled.
UPDATE integrations SET etag = sqlc.narg(etag), last_modified = sqlc.narg(last_modified), next_poll_at = @next_poll_at,
  last_synced_at = COALESCE(sqlc.narg(last_synced_at), last_synced_at), last_error = sqlc.narg(last_error), status = @status
WHERE id = @id AND deleted_at IS NULL AND status <> 'paused' AND config = @config;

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
UPDATE articles SET status = @status, source_updated_at = GREATEST(source_updated_at, sqlc.narg(source_updated_at)), revision = revision + 1 WHERE id = @id RETURNING *;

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
SELECT * FROM webhooks WHERE workspace_id = @workspace_id AND deleted_at IS NULL AND 'automation' = ANY(events)
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
ORDER BY created_at DESC;

-- name: IntgGetWebhook :one
SELECT * FROM webhooks WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL AND 'automation' = ANY(events);

-- name: IntgSoftDeleteWebhook :execrows
UPDATE webhooks SET deleted_at = now(), active = false WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: IntgRecordWebhookResult :exec
UPDATE webhooks SET failure_count = CASE WHEN @ok::boolean THEN 0 ELSE failure_count + 1 END WHERE id = @id;

-- name: IntgSetPostArticle :execrows
UPDATE posts SET article_id = @article_id WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND id = @id AND deleted_at IS NULL;

-- name: IntgListArticlePosts :many
SELECT id FROM posts WHERE workspace_id = @workspace_id AND article_id = @article_id AND deleted_at IS NULL ORDER BY id;

-- name: IntgListPostTargetStates :many
SELECT t.id, t.status, EXISTS (SELECT 1 FROM publishing_jobs j WHERE j.post_target_id = t.id
  AND j.status IN ('queued', 'dispatched', 'running', 'retry_wait', 'reconciling')) AS has_open_job
FROM post_targets t WHERE t.post_id = @post_id ORDER BY t.id;

-- name: IntgGetPostSync :one
SELECT * FROM article_post_syncs WHERE post_id = @post_id;

-- name: IntgMarkPostHandled :exec
INSERT INTO article_post_syncs (post_id, workspace_id, article_id, handled_revision, handled_hash)
VALUES (@post_id, @workspace_id, @article_id, @handled_revision, @handled_hash)
ON CONFLICT (post_id) DO UPDATE SET article_id = EXCLUDED.article_id, handled_revision = EXCLUDED.handled_revision,
  handled_hash = EXCLUDED.handled_hash, waiting_revision = NULL, updated_at = now();

-- name: IntgMarkPostWaiting :exec
INSERT INTO article_post_syncs (post_id, workspace_id, article_id, handled_revision, handled_hash, waiting_revision)
VALUES (@post_id, @workspace_id, @article_id, 0, ''::bytea, @waiting_revision::int)
ON CONFLICT (post_id) DO UPDATE SET waiting_revision = EXCLUDED.waiting_revision, updated_at = now();

-- name: IntgCopyPostArticle :exec
UPDATE posts d SET article_id = s.article_id FROM posts s
WHERE d.id = @post_id AND s.id = @source_id AND d.workspace_id = @workspace_id AND s.workspace_id = @workspace_id AND s.article_id IS NOT NULL;

-- name: IntgCopyPostSync :exec
INSERT INTO article_post_syncs (post_id, workspace_id, article_id, handled_revision, handled_hash)
SELECT @post_id::uuid, src.workspace_id, src.article_id, src.handled_revision, src.handled_hash FROM article_post_syncs src
WHERE src.post_id = @source_id AND src.workspace_id = @workspace_id;

-- name: IntgSetArticleExpiry :exec
UPDATE articles SET expires_at = sqlc.narg(expires_at) WHERE id = @id;

-- name: IntgPurgeDeliveries :execrows
DELETE FROM webhook_deliveries WHERE received_at < @before;

-- name: IntgHoldArticleEvent :exec
-- A publication that was held back stays a publication, whatever changed afterwards.
UPDATE articles SET unannounced_event = CASE WHEN unannounced_event = 'published' THEN 'published' ELSE sqlc.arg(event)::text END WHERE id = @id;

-- name: IntgClearArticleEvent :exec
UPDATE articles SET unannounced_event = NULL WHERE id = @id;

-- name: IntgClearPollError :exec
UPDATE integrations SET last_error = NULL WHERE id = @id;

-- name: IntgResetSync :exec
-- The sheet or its mapping changed: the next activation starts over, with the choice about existing rows.
UPDATE integrations SET last_synced_at = NULL, last_error = NULL WHERE id = @id;

-- name: IntgLockUnchanged :one
-- Held while one polled row is stored.
SELECT id FROM integrations WHERE id = @id AND deleted_at IS NULL AND status <> 'paused' AND config = @config FOR SHARE;
