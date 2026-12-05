-- Stock counts "effective" availability: available keys plus keys whose
-- reservation already ran out. Production has no background reaper (it would
-- keep Neon awake), so an abandoned reservation is only released lazily when
-- the next order is placed; without this, the product would look sold out
-- until then. The product listing (internal/catalog/list.go) uses the same rule.

-- name: GetProductBySlug :one
SELECT p.id, p.slug, p.name, p.type, p.description, p.cover_url, p.release_date,
       pl.id AS platform_id, pl.slug AS platform_slug, pl.name AS platform_name,
       r.id AS region_id, r.slug AS region_slug, r.name AS region_name
FROM products p
JOIN platforms pl ON pl.id = p.platform_id
JOIN regions r ON r.id = p.region_id
WHERE p.slug = $1;

-- name: ListProductGenres :many
SELECT g.id, g.slug, g.name
FROM product_genres pg
JOIN genres g ON g.id = pg.genre_id
WHERE pg.product_id = $1
ORDER BY g.name;

-- name: ListOffersForProduct :many
SELECT o.id, o.price_cents, o.original_price_cents, o.currency,
       s.id AS seller_id, s.name AS seller_name, s.rating AS seller_rating, s.sales_count AS seller_sales_count,
       (SELECT count(*) FROM license_keys k
        WHERE k.offer_id = o.id
          AND (k.status = 'available' OR (k.status = 'reserved' AND k.reserved_until < now())))::int AS stock
FROM offers o
JOIN sellers s ON s.id = o.seller_id
WHERE o.product_id = $1
ORDER BY o.price_cents, o.id;

-- name: ListOfferStock :many
SELECT o.id, o.price_cents, o.currency,
       (SELECT count(*) FROM license_keys k
        WHERE k.offer_id = o.id
          AND (k.status = 'available' OR (k.status = 'reserved' AND k.reserved_until < now())))::int AS stock
FROM offers o
WHERE o.id = ANY(@ids::bigint[])
ORDER BY o.id;
