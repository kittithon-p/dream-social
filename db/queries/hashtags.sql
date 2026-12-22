-- name: ListHashtagSets :many
SELECT * FROM hashtag_sets WHERE workspace_id = @workspace_id AND brand_id = @brand_id ORDER BY lower(name), id;

-- name: CountHashtagSets :one
SELECT count(*) FROM hashtag_sets WHERE brand_id = @brand_id;

-- name: CreateHashtagSet :one
INSERT INTO hashtag_sets (workspace_id, brand_id, name, tags) VALUES (@workspace_id, @brand_id, @name, @tags) RETURNING *;

-- name: UpdateHashtagSet :one
UPDATE hashtag_sets SET name = @name, tags = @tags WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND id = @id RETURNING *;

-- name: DeleteHashtagSet :execrows
DELETE FROM hashtag_sets WHERE workspace_id = @workspace_id AND brand_id = @brand_id AND id = @id;
