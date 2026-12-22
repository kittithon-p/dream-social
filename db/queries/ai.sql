-- Queries owned by internal/ai (Phase 5). Names are prefixed with AI.

-- name: AICreateProvider :one
INSERT INTO ai_providers (id, workspace_id, provider, name, base_url, api_key_enc, models, default_model, is_default, enabled)
VALUES (@id, @workspace_id, @provider, @name, sqlc.narg(base_url), sqlc.narg(api_key_enc), @models, @default_model, @is_default, @enabled)
RETURNING *;

-- name: AIListProviders :many
SELECT * FROM ai_providers WHERE workspace_id = @workspace_id AND deleted_at IS NULL ORDER BY is_default DESC, created_at;

-- name: AIGetProvider :one
SELECT * FROM ai_providers WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: AIGetDefaultProvider :one
SELECT * FROM ai_providers WHERE workspace_id = @workspace_id AND is_default AND enabled AND deleted_at IS NULL;

-- name: AIUpdateProvider :one
UPDATE ai_providers SET name = @name, base_url = sqlc.narg(base_url), api_key_enc = sqlc.narg(api_key_enc), models = @models,
  default_model = @default_model, is_default = @is_default, enabled = @enabled
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL
RETURNING *;

-- name: AIClearDefaultProvider :exec
UPDATE ai_providers SET is_default = false WHERE workspace_id = @workspace_id AND is_default AND id <> @keep_id;

-- name: AISoftDeleteProvider :execrows
UPDATE ai_providers SET deleted_at = now(), is_default = false, enabled = false WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: AILockBrand :one
-- Serializes budget checks per brand (two concurrent calls cannot both pass the last baht of budget).
SELECT id, workspace_id, name, timezone, ai_settings, status FROM brands WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: AIGetBrand :one
SELECT id, workspace_id, name, timezone, ai_settings, status FROM brands WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL;

-- name: AISpentThisMonth :one
SELECT COALESCE(SUM(cost_usd_micros), 0)::bigint AS spent_usd_micros,
  COUNT(*) FILTER (WHERE cost_usd_micros IS NULL)::bigint AS unknown_cost_calls
FROM ai_usage WHERE brand_id = @brand_id AND usage_month = @usage_month AND status IN ('reserved', 'succeeded', 'failed');

-- name: AIInsertUsage :one
INSERT INTO ai_usage (workspace_id, brand_id, ai_provider_id, provider, model, task, actor_type, actor_user_id, input_tokens, output_tokens,
  cost_usd_micros, fx_usd_thb, cost_thb_micros, usage_month, status, request_id)
VALUES (@workspace_id, sqlc.narg(brand_id), sqlc.narg(ai_provider_id), @provider, @model, @task, @actor_type, sqlc.narg(actor_user_id), @input_tokens,
  @output_tokens, sqlc.narg(cost_usd_micros), sqlc.narg(fx_usd_thb), sqlc.narg(cost_thb_micros), @usage_month, @status, @request_id)
RETURNING id;

-- name: AISettleUsage :exec
UPDATE ai_usage SET status = @status, model = @model, input_tokens = @input_tokens, output_tokens = @output_tokens,
  cost_usd_micros = sqlc.narg(cost_usd_micros), cost_thb_micros = sqlc.narg(cost_thb_micros)
WHERE id = @id AND status = 'reserved';

-- name: AIUsageReport :many
SELECT brand_id, provider, model, task, status, COUNT(*)::bigint AS calls,
  COALESCE(SUM(input_tokens), 0)::bigint AS input_tokens, COALESCE(SUM(output_tokens), 0)::bigint AS output_tokens,
  COALESCE(SUM(cost_usd_micros), 0)::bigint AS cost_usd_micros, COALESCE(SUM(cost_thb_micros), 0)::bigint AS cost_thb_micros,
  COUNT(*) FILTER (WHERE cost_usd_micros IS NULL)::bigint AS unknown_cost_calls
FROM ai_usage
WHERE workspace_id = @workspace_id AND usage_month = @usage_month
  AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR brand_id = ANY(sqlc.narg(brand_ids)::uuid[]))
  AND (sqlc.narg(brand_id)::uuid IS NULL OR brand_id = sqlc.narg(brand_id)::uuid)
GROUP BY brand_id, provider, model, task, status
ORDER BY brand_id, provider, model, task, status;

-- name: AIBudgetAlreadyBlocked :one
SELECT EXISTS (SELECT 1 FROM ai_usage WHERE brand_id = @brand_id::uuid AND usage_month = @usage_month AND status = 'blocked_budget');
