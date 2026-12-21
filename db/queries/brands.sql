-- name: CreateBrand :one
INSERT INTO brands (workspace_id, name, slug, color, description, timezone, default_language, guidelines, ai_settings, publishing_rules, approval_policy)
VALUES (@workspace_id, @name, @slug, @color, @description, @timezone, @default_language, @guidelines, @ai_settings, @publishing_rules, @approval_policy)
RETURNING *;

-- name: GetBrand :one
SELECT * FROM brands WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: ListBrands :many
SELECT * FROM brands WHERE workspace_id = @workspace_id AND deleted_at IS NULL
AND (sqlc.narg(brand_ids)::uuid[] IS NULL OR id = ANY(sqlc.narg(brand_ids)::uuid[]))
ORDER BY name;

-- name: UpdateBrand :one
UPDATE brands SET name = @name, slug = @slug, color = @color, description = @description, timezone = @timezone,
  default_language = @default_language, status = @status, guidelines = @guidelines, ai_settings = @ai_settings,
  publishing_rules = @publishing_rules, approval_policy = @approval_policy
WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL RETURNING *;

-- name: SoftDeleteBrand :execrows
UPDATE brands SET deleted_at = now(), status = 'archived' WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: CountBrandsInWorkspace :many
SELECT id FROM brands WHERE workspace_id = $1 AND id = ANY(@ids::uuid[]) AND deleted_at IS NULL;

-- name: CreateWebsite :one
INSERT INTO websites (workspace_id, brand_id, name, url, cms_type) VALUES (@workspace_id, @brand_id, @name, @url, @cms_type) RETURNING *;

-- name: ListWebsites :many
SELECT * FROM websites WHERE workspace_id = $1 AND brand_id = $2 AND deleted_at IS NULL ORDER BY created_at;

-- name: GetWebsite :one
SELECT * FROM websites WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: UpdateWebsite :one
UPDATE websites SET name = @name, url = @url, cms_type = @cms_type WHERE workspace_id = @workspace_id AND id = @id AND deleted_at IS NULL RETURNING *;

-- name: SoftDeleteWebsite :execrows
UPDATE websites SET deleted_at = now() WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;
