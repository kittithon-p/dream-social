-- name: GetMediaVariants :one
SELECT variants FROM media_assets WHERE id = $1;
