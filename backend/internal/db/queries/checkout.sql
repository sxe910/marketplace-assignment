-- Order state machine: pending -> paid | failed | expired.
-- Every transition is guarded by "WHERE status = 'pending'", so a repeated or
-- racing request can never move an order twice.

-- name: ReleaseExpiredReservations :execrows
-- Expires unpaid orders past their deadline and puts their keys back on sale.
-- Runs lazily before each reservation and order read, and from the optional
-- background reaper.
WITH expired AS (
    UPDATE orders
    SET status = 'expired'
    WHERE status = 'pending' AND expires_at < now()
    RETURNING id
)
UPDATE license_keys k
SET status = 'available', order_id = NULL, order_item_id = NULL, reserved_until = NULL
FROM expired e
WHERE k.order_id = e.id AND k.status = 'reserved';

-- name: GetOrderIDByIdempotencyKey :one
SELECT id FROM orders WHERE user_id = $1 AND idempotency_key = $2;

-- name: PriceOffers :many
SELECT id, price_cents, currency FROM offers WHERE id = ANY(@ids::bigint[]);

-- name: CreateOrder :one
INSERT INTO orders (user_id, total_cents, currency, idempotency_key, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: CreateOrderItem :one
INSERT INTO order_items (order_id, offer_id, unit_price_cents, quantity)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: LockAvailableKeys :many
-- SKIP LOCKED: concurrent checkouts take different keys instead of waiting
-- on each other; a buyer who gets fewer keys than requested gets a 409.
SELECT id FROM license_keys
WHERE offer_id = @offer_id AND status = 'available'
ORDER BY id
LIMIT @qty
FOR UPDATE SKIP LOCKED;

-- name: ReserveKeys :execrows
UPDATE license_keys
SET status = 'reserved', order_id = @order_id, order_item_id = @order_item_id, reserved_until = @reserved_until
WHERE id = ANY(@ids::bigint[]) AND status = 'available';

-- name: GetOrderForUser :one
SELECT id, status, total_cents, currency, payment_ref, failure_reason, expires_at, paid_at, created_at
FROM orders
WHERE id = $1 AND user_id = $2;

-- name: GetOrderForUpdate :one
SELECT id, status, total_cents, currency, payment_ref, expires_at
FROM orders
WHERE id = $1
FOR UPDATE;

-- name: ListOrderItems :many
SELECT oi.id, oi.offer_id, oi.unit_price_cents, oi.quantity,
       p.slug AS product_slug, p.name AS product_name, p.cover_url AS product_cover_url,
       pl.id AS platform_id, pl.slug AS platform_slug, pl.name AS platform_name,
       r.id AS region_id, r.slug AS region_slug, r.name AS region_name,
       s.id AS seller_id, s.name AS seller_name
FROM order_items oi
JOIN offers o ON o.id = oi.offer_id
JOIN products p ON p.id = o.product_id
JOIN platforms pl ON pl.id = p.platform_id
JOIN regions r ON r.id = p.region_id
JOIN sellers s ON s.id = o.seller_id
WHERE oi.order_id = $1
ORDER BY oi.id;

-- name: MarkKeysRevealed :exec
UPDATE license_keys SET revealed_at = now()
WHERE order_id = $1 AND status = 'sold' AND revealed_at IS NULL;

-- name: ListSoldKeys :many
SELECT id, order_item_id, code_encrypted, revealed_at
FROM license_keys
WHERE order_id = $1 AND status = 'sold'
ORDER BY id;

-- name: ListOrdersForUser :many
SELECT o.id, o.status, o.total_cents, o.currency, o.created_at,
       COALESCE((SELECT sum(i.quantity) FROM order_items i WHERE i.order_id = o.id), 0)::int AS item_count
FROM orders o
WHERE o.user_id = $1
ORDER BY o.created_at DESC
LIMIT 50;

-- name: SetPaymentRef :execrows
-- Records the payment and extends the hold, so the keys stay reserved while
-- the provider processes it and the result can't arrive after expiry. Set
-- once per order (payment_ref IS NULL), so it can't be used to hold keys
-- indefinitely.
UPDATE orders
SET payment_ref = @payment_ref,
    expires_at  = GREATEST(expires_at, now() + make_interval(secs => @hold_secs::int))
WHERE id = @id AND status = 'pending' AND payment_ref IS NULL AND expires_at > now();

-- name: LockUser :exec
-- Serializes one user's order placements, so the pending-order cap can't be
-- raced past by parallel requests.
SELECT id FROM users WHERE id = $1 FOR UPDATE;

-- name: CountPendingOrders :one
SELECT count(*)::int FROM orders
WHERE user_id = $1 AND status = 'pending' AND expires_at > now();

-- name: MarkOrderPaid :execrows
UPDATE orders SET status = 'paid', paid_at = now()
WHERE id = $1 AND status = 'pending' AND expires_at > now();

-- name: SellOrderKeys :execrows
UPDATE license_keys SET status = 'sold', reserved_until = NULL
WHERE order_id = $1 AND status = 'reserved';

-- name: MarkOrderFailed :execrows
UPDATE orders SET status = 'failed', failure_reason = @failure_reason
WHERE id = @id AND status = 'pending';

-- name: ReleaseOrderKeys :execrows
UPDATE license_keys
SET status = 'available', order_id = NULL, order_item_id = NULL, reserved_until = NULL
WHERE order_id = $1 AND status = 'reserved';

-- name: InsertPaymentEvent :execrows
-- Recording each provider event once makes webhook retries harmless:
-- 0 rows means this event was already processed.
INSERT INTO payment_events (provider_event_id, order_id, type, payload)
VALUES (@provider_event_id, (SELECT o.id FROM orders o WHERE o.id = @order_id::uuid), @type, @payload)
ON CONFLICT (provider_event_id) DO NOTHING;
