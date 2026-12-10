# Backend (Go)

REST API for the marketplace. Design: [`../docs/architecture.md`](../docs/architecture.md).

## Run locally

```sh
docker compose up -d db          # from the repo root: Postgres 17 on :5432 (+ eneba_test database)
cd backend
go run ./cmd/seed                # migrate + load demo data (if already seeded: only sync cover URLs)
go run ./cmd/api                 # http://localhost:8080
```

No `.env` is needed for development; every setting has a local default (see `.env.example`).

| Command | What it does |
|---|---|
| `go run ./cmd/seed --reset` | Wipe **all** data (users and orders too) and reseed |
| `go test ./...` | All tests. DB tests use the `eneba_test` database (`TEST_DATABASE_URL` to override), refuse Neon URLs, run each test in a rolled-back transaction, and are skipped if Postgres isn't running (set `REQUIRE_DB=1` in CI to fail instead) |
| `docker run --rm -v "${PWD}:/src" -w /src sqlc/sqlc:1.30.0 generate` | Regenerate `internal/db/*.go` after editing `internal/db/queries/*.sql` or migrations (sqlc runs in Docker because it needs cgo on Windows) |
| `docker build -t eneba-api .` | Production image (distroless, ~40 MB) |

Migrations in `migrations/` are embedded and applied by the API at startup (goose).

## Endpoints

| Method | Path | Auth | Notes |
|---|---|---|---|
| GET | `/healthz` | – | Liveness for Render. Does not touch the database |
| GET | `/api/lookups` | – | Platforms, regions and genres (cached 10 min) |
| GET | `/api/products` | – | `q, platform, region, type, genre` (comma-separated slugs), `price_min, price_max` (euros), `in_stock, sort, page, per_page` (≤ 48). Returns items, facet counts, price range, page meta and `did_you_mean`. Counts cached 30 s per filter set |
| GET | `/api/products/{slug}` | – | Details and all offers, cheapest first; the cheapest in-stock offer has `is_best_price`. Each offer has `discount_percent` |
| GET | `/api/search/suggest?q=` | – | Top 8 matches with `highlight` ranges (UTF-16 offsets). Cached 60 s |
| POST | `/api/cart/quote` | – | `{items: [{offer_id, quantity, seen_price_cents?}]}` → current unit prices, `line_total_cents`, `total_cents`, a status per line (`ok`, `price_changed`, `low_stock`, `sold_out`, `unavailable`) and `can_checkout`. The cart and checkout pages show only these numbers |
| GET | `/api/homepage` | – | Enabled blocks in order, each with its data `endpoint` (cached 60 s) |
| GET | `/api/blocks/{id}` | – | One block's data from its provider (cached 60 s) |
| POST | `/api/auth/register`, `/api/auth/login` | – | `{email, password}` → `{token, user}`. 10 requests/min per IP |
| GET | `/api/me` | Bearer | Current user |
| POST | `/api/orders` | Bearer | `{items: [{offer_id, quantity}]}` + `Idempotency-Key` header. Reserves keys for 15 min. 201 new, 200 replay, 409 `insufficient_stock` with per-item details |
| GET | `/api/orders`, `/api/orders/{id}` | Bearer | History; one order with decrypted keys once paid. Other users' orders are 404 |
| POST | `/api/orders/{id}/pay` | Bearer | `{card_number, expiry, cvc}` → 202 `{payment_ref, status: "processing"}` |
| POST | `/api/payments/webhook` | HMAC | Provider events, `Webhook-Signature: t=…,v1=…` |

Errors are always `{"error": {"code", "message", "details?"}}`.

**All price maths happens here.** Discounts (`discount_percent`, rounded half up, the same formula as the discount sort),
line totals and totals are computed by the API; the frontend only formats and displays them. `original_price_cents`
is only sent when it is a real discount (greater than the price).

**Test cards** (any future expiry, any CVC): `4242 4242 4242 4242` succeeds, `4000 0000 0000 0002` is declined,
`4000 0000 0000 9995` fails with insufficient funds. The simulated gateway answers at once, then posts a signed webhook
to the API itself after `PAYMENT_DELAY` (1.5 s), retrying failed deliveries.

**Passwords** are hashed with argon2id (32 MiB, t=2, p=1, PHC string format). At most 4 hashes run at once, so a burst
of logins can't exhaust a 512 MB instance.

## Layout

```
cmd/api          server wiring, graceful shutdown
cmd/seed         deterministic demo data (refuses Neon without --allow-remote)
internal/config  env settings; secrets required when APP_ENV=production
internal/db      pgx pool (Neon-friendly: MinConns=0), migrations, sqlc code + queries/, error helpers
internal/dbtest  migrated pool / rolled-back transaction for tests (local DB only)
internal/httpapi router and middleware
internal/httpx   JSON responses and errors
internal/auth    register/login, argon2id hashing, JWT, auth middleware
internal/catalog lookups, product listing with facets (list.go), product page, offers, suggest
internal/search  normalization, match/ranking SQL, highlight ranges
internal/checkout orders, key reservation, payments, webhook handling, expiry
internal/payment Gateway interface, simulated gateway, webhook signing
internal/homepage BlockProvider registry and providers
internal/keys    AES-256-GCM encryption of license key codes
internal/cache   small in-memory TTL cache (bounded for user-keyed caches)
migrations       goose SQL
```
