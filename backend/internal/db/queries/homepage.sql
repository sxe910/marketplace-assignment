-- name: ListEnabledBlocks :many
SELECT id, type, title FROM homepage_blocks WHERE enabled ORDER BY position, id;

-- name: GetEnabledBlock :one
SELECT id, type, title, config FROM homepage_blocks WHERE id = $1 AND enabled;

-- name: ListActiveBanners :many
SELECT id, title, subtitle, image_url, link_url
FROM banners
WHERE active
ORDER BY position, id
LIMIT $1;
