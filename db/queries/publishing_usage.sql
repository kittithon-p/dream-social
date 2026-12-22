-- name: InsertPublishingAPIUsage :exec
INSERT INTO api_usage (workspace_id, brand_id, social_account_id, provider, operation, units, cost_usd_micros, publishing_attempt_id, http_status)
VALUES (@workspace_id, sqlc.narg(brand_id), sqlc.narg(social_account_id), @provider, @operation, @units, sqlc.narg(cost_usd_micros),
  sqlc.narg(publishing_attempt_id), sqlc.narg(http_status));
