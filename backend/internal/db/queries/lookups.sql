-- name: ListPlatforms :many
SELECT id, slug, name FROM platforms ORDER BY name;

-- name: ListRegions :many
SELECT id, slug, name FROM regions ORDER BY id;

-- name: ListGenres :many
SELECT id, slug, name FROM genres ORDER BY name;
