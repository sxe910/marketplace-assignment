# Eneba Marketplace: Architecture Plan (v2: Go backend)

## Context
This plan covers the Eneba Intern Assignment 2027 (`Eneba Internship Assignment.pdf`), due 7 days after it was received. The task is to build a marketplace web app in Eneba's style with these parts:
- Store: catalog with filters, sorting and search
- Homepage: blocks fed by their own backend sources, nothing hardcoded
- Search that copes with typos
- Product page that compares several sellers' offers
- Checkout: cart, simulated payment, digital key delivery
- Authentication: checkout and order history need sign-in
- Eneba styling

**Required stack:** React (TypeScript preferred), a Go backend with REST, and any database.

**Deliverables:** a GitHub repo, a public free-tier URL, and the full AI chat log.

The spec says "a few features done in depth beat many done minimally". The project folder was empty when this plan was written, so there was no existing code to reuse.

## Implementation status (updated 2026-12-10)
This document started as the plan and is now kept in step with the code. Where the code differs from the original plan, the section says so ("Changed from plan").

| Area | Status |
|---|---|
| Checkout & keys, search & catalog, auth, homepage blocks, styling | Done |
| CI (`.github/workflows/ci.yml`) | Done |
| `openapi.yaml` + generated frontend types | **Not done.** `frontend/src/api/types.ts` is written by hand to match the Go handlers |
| Playwright end-to-end purchase test (stretch) | Not done |
| `StripeGateway` (stretch) | Not done |
| Root `README.md` | Done (setup, live URLs, scope) |
| `docs/ai-conversation-log.md` | Kept locally, not in git; to be checked against every `/export` transcript before submitting |
| `docs/decisions.md` | Not done; decisions are recorded in this document |
| Deploy (Neon, Render, Vercel) | **Done 2026-12-10.** Frontend https://marketplace-assignment-dun.vercel.app, API https://eneba-api-4va5.onrender.com. Steps and checks: [`deploy.md`](deploy.md) |

Known weak points are listed in [Known limitations](#known-limitations).

**Priority order (decided by the user):**
1. Checkout & keys
2. Search & catalog
3. Styling
4. Homepage blocks

Every part still meets the spec. Items lower in the list get less depth.

## Stack decisions
| Area | Choice | Why |
|---|---|---|
| Backend | **Go 1.27**, chi v5 router, REST. A hand-written `openapi.yaml` is planned but not written yet; `backend/README.md` lists the endpoints | chi is small and standard and has good middleware (CORS, request ID, rate limiting via `httprate`) |
| Database access | **pgx/v5 + sqlc** for typed queries; the dynamic catalog query is assembled by hand in `internal/catalog/list.go`, always with positional parameters | No ORM: the SQL is explicit and easy to explain. (Squirrel was planned, but the facet query is one CTE with per-filter flags, which plain SQL expresses more clearly) |
| Migrations | **goose**, embedded and run at startup; `cmd/seed` loads the demo data | One binary and one deploy step |
| Database | **PostgreSQL + `pg_trgm`** | Row locking for key reservation, plus trigram fuzzy search |
| Auth | **argon2id** password hashes (32 MiB, t=2, p=1; at most 4 at once) plus **JWT** (HS256, 24 h) in the `Authorization: Bearer` header | argon2id is OWASP's first choice and memory-hard; the concurrency cap keeps it within Render's 512 MB. JWTs are stateless and work across the Vercel→Render domains without cookie or CSRF problems |
| Frontend | React 19 + TS + Vite, React Router, TanStack Query, Zustand (cart and auth, both persisted to localStorage), Tailwind v4 with Eneba tokens, oxlint. API types are hand-written in `src/api/types.ts` for now; the plan is to generate them from `openapi.yaml` with `openapi-typescript` | Until the types are generated, nothing checks automatically that the frontend's types match the Go API |
| Hosting | **Vercel** (frontend), **Render Docker** (API, distroless image, Frankfurt, `render.yaml` Blueprint), **Neon** (Postgres 18, AWS Frankfurt) | All free tiers, all in the same region. Render sits behind Cloudflare plus its own load balancer and an internal proxy, so `TRUSTED_PROXY_HOPS` is 3 there |

## Repository layout
```
/backend
  cmd/api/main.go          wiring, config, graceful shutdown, optional background reaper
  cmd/seed/                demo data (refuses Neon without --allow-remote)
  internal/config          env settings; secrets required when APP_ENV=production
  internal/httpapi         router, middleware (client IP, logging, recover, CORS), rate limits
  internal/httpx           JSON responses and the error envelope
  internal/auth            register/login, JWT, argon2id hashing, auth middleware
  internal/catalog         lookups, product listing + facets (list.go), product page, cart quote
  internal/search          normalization, match and ranking SQL, highlight ranges
  internal/checkout        order state machine, key reservation, payments, webhook, expiry
  internal/payment         Gateway interface, SimulatedGateway, webhook signing
  internal/keys            AES-256-GCM encryption of key codes
  internal/homepage        BlockProvider interface + registry + providers
  internal/cache           small in-memory TTL cache
  internal/db              pgx pool, migrations runner, sqlc generated code, queries/*.sql
  internal/dbtest          migrated pool / rolled-back transaction for tests (local DB only)
  migrations/*.sql         goose, embedded in the binary
  Dockerfile, sqlc.yaml    (openapi.yaml: planned, not written)
/frontend                  Vite React TS app
/docs                      architecture.md (ai-conversation-log.md, decisions.md: not written yet)
/docker/initdb             creates the eneba_test database for local tests
/.github/workflows/ci.yml  CI (see Testing)
docker-compose.yml         Postgres for local dev (+ optional API container)
README.md                  setup, scope justification, live URLs (not written yet)
```
**Changed from plan:** handlers and services are separate (`handler.go` → `service.go` → sqlc queries), but services depend on concrete types (`*pgxpool.Pool`, `*db.Queries`, `*catalog.Store`) rather than interfaces. The one real interface is `payment.Gateway`. Database code is tested against a real Postgres instead, each test in a rolled-back transaction (`internal/dbtest`). The planned `SearchService` became the `internal/search` helpers plus `catalog.Store`, because search is a filter in the same listing query.

## Data model
- `platforms`, `regions`, `genres` (lookup tables); `product_genres` links products to genres
- `products`: id, slug, name, name_normalized (GIN trigram index), description, type (`game`, `dlc`, `gift_card`, `subscription`), platform_id, region_id, cover_url, release_date, popularity (a ranking boost for search and the "popular" sort)
- `sellers`: name, rating, sales_count
- `offers`: product_id, seller_id (one offer per seller per product), price_cents, original_price_cents (≥ price when set), currency
- `license_keys`: offer_id, code_encrypted (nonce ‖ ciphertext), status (`available`, `reserved`, `sold`), order_id, order_item_id, reserved_until, revealed_at
  - A CHECK constraint keeps the status and the order links consistent: available keys have no order, reserved keys have an order, an item and `reserved_until`, sold keys have an order and an item.
  - **Changed from plan:** stock is not stored in a view or a cached column. It is counted live: the available keys, plus reserved keys whose `reserved_until` has passed but which haven't been released yet (`effectiveStockSQL` in `catalog/list.go`). A partial index on `(offer_id, id) WHERE status = 'available'` keeps the count fast.
- `users`: id, email (unique, citext), password_hash, created_at
- `orders`: id (random UUID, so ids can't be guessed), user_id, status, total_cents, currency, idempotency_key (unique per user), payment_ref (unique), failure_reason (only when `failed`; migration 00002), expires_at, paid_at, created_at, updated_at (set by a trigger)
- `order_items`: order_id, offer_id (unique per order), unit_price_cents, quantity
- `payment_events`: provider_event_id (unique), order_id, type, payload, received_at. Recording each event makes repeated webhook calls safe.
- `banners`, `homepage_blocks` (position, type, title, config JSONB, enabled)

**Seed data:** about 150 products, 6 sellers, 2–5 offers per product, keys for each offer. A few offers get only 1–2 keys so the out-of-stock case can be shown. Games and DLC link to their cover art on Steam's public image CDN, or the Microsoft Store's for the two titles not on Steam (`coverURLs` in `cmd/seed/data.go`; each URL was checked to load). Gift cards and subscriptions have no cover, and the frontend draws a generated one, which it also does when an image fails to load. Running the seed on an already-seeded database only syncs the cover URLs (one `UPDATE`), so existing users and orders are kept. **Changed from plan:** covers were going to be placeholder art.

## 1. Checkout & keys (deepest)
**Order states:** `pending` → `paid` | `failed` | `expired`. Every change is guarded in SQL (`UPDATE … WHERE status='pending'`), so a duplicate request can't move an order twice.

**`POST /api/orders`** (needs sign-in and an `Idempotency-Key` header of 8–128 characters)
1. If the user already sent this key, return the existing order (`200`; a new order is `201`).
2. Validate the items: 1–20 lines, at most 10 of each; repeated offers are merged.
3. In one transaction:
   - Lock the user's row (`SELECT … FOR UPDATE`), so one user's parallel checkouts queue up. Then check the idempotency key again and refuse a 4th unpaid order (`409 too_many_pending_orders`).
   - Re-price every item from the database (prices from the client are ignored). Mixed currencies and totals over int32 are refused.
   - Insert the order and its items, then for each item: `SELECT id FROM license_keys WHERE offer_id=$1 AND status='available' ORDER BY id LIMIT $2 FOR UPDATE SKIP LOCKED`.
   - If fewer keys come back than requested for any item, roll back and return `409 insufficient_stock` listing every short item.
   - Otherwise mark the keys `reserved` (with order id, item id and `reserved_until = now()+15m`).
4. Respond with the order, total and expiry time. The frontend shows a countdown.

A race between two requests with the same key ends on the unique `(user_id, idempotency_key)` constraint, and both get the same order.

**`POST /api/orders/{id}/pay`**: calls `Gateway.CreatePayment` and returns `202 {payment_ref, status: "processing"}`.
- The `SimulatedGateway` works like a real provider: test card `4242…` succeeds, `4000…0002` is declined, and `4000…9995` fails for insufficient funds. A bad number (Luhn), expiry or CVC is refused at once (`422 invalid_card`).
- The gateway is called with the idempotency key `order:<id>`, so parallel pay requests for one order make one charge. A repeated pay on an order that already has a `payment_ref` returns the same payment.
- A payment isn't started within 30 s of expiry. Once started, the hold is extended to at least 10 minutes from now, so the result arrives while the keys are still reserved. `payment_ref` can be set only once, so this can't hold keys forever.
- The result arrives **asynchronously** as a signed webhook. After `PAYMENT_DELAY` (1.5 s) the gateway posts an HMAC-SHA256 signed event to `/api/payments/webhook`, retrying up to 4 times. Delivery and the gateway's idempotency memory are **in process and in memory** (see [Known limitations](#known-limitations)).

**`POST /api/payments/webhook`** (exempt from the per-IP limits; authenticated by its signature)
- The signature header is `t=<unix>,v1=<hex>`, an HMAC over `<t>.<raw body>`, checked in constant time before anything is parsed. Deliveries older than 5 minutes are refused.
- In one transaction: record the event id (a repeated event is acknowledged and ignored), then lock the order row.
- Events whose `payment_ref`, amount or currency don't match the order are ignored. A successful one is logged as "refund needed".
- Succeeded: mark the order `paid` and its keys `sold`.
- Failed: mark the order `failed` with the provider's `failure_reason` and release the keys back to `available`.
- A success that arrives after the order expired is rejected and logged. A real system would refund it.

**Expiry:** `ReleaseExpired` expires every pending order past its deadline and releases its keys, in one SQL statement. It runs lazily before every reservation, pay, order read and order list, because production has no background job (see the Neon budget). In development a goroutine also runs it every `REAPER_INTERVAL` (30 s). Listings and stock counts treat expired reservations as available even before they are released.

**Keys:**
- Codes are encrypted at rest with AES-256-GCM; the encryption key comes from `KEY_ENCRYPTION_KEY`.
- They are only decrypted for `GET /api/orders/{id}`, when the caller owns the order and it is paid. The first time a key is shown, `revealed_at` is set. Someone else's order is `404`, not `403`.
- `GET /api/orders` lists the user's 50 most recent orders.

**Frontend:** cart → checkout summary (with live stock check) → payment form → "processing" screen that polls the order status → order page that reveals the keys (with copy-to-clipboard).

**Stretch goal:** a `StripeGateway` (test mode) behind the same interface.

## 2. Search & catalog
**Search** (`internal/search` + `catalog.Store`; search is one more filter in the listing query)
- Normalize the text: lowercase, strip accents and punctuation, collapse whitespace. `name_normalized` is stored in the same form, so the query needs no `LIKE` escaping.
- A product matches if either of these holds (both can use the trigram index):
  - `name_normalized LIKE '%'||q||'%'` (partial names; this also covers a prefix match on any word)
  - `q <% name_normalized` (typos). This is the operator form of `word_similarity(q, name_normalized) >= threshold`; only the operator can use the trigram index. The migration sets `pg_trgm.word_similarity_threshold = 0.3` for the database, because the default 0.6 is too strict ("witcer" would match nothing).
- Score = 3·(some word starts with q) + 2·word_similarity + similarity + popularity/10000 (at most +0.1, so popularity only breaks near-ties).
- "Did you mean": only when the search text alone matches nothing (not when filters emptied the page). It is the closest title with `word_similarity ≥ 0.2`, with the platform/region suffix removed.

**Endpoints**
- `GET /api/products?q=&platform=&region=&type=&genre=&price_min=&price_max=&in_stock=&sort=relevance|price_asc|price_desc|newest|popular|discount&page=&per_page=` returns:
  - items with lowest price, offer count and discount
  - **facet counts**: each facet is counted with every other filter applied (the usual faceted-search behavior)
  - price range and pagination meta
  - The listing is two queries: `Stats` (total, facets, price range and the text-only match count, in one round trip, cached) and `List` (the page, not cached). Each product is joined to its cheapest in-stock offer with a `LATERAL` subquery.
- `GET /api/search/suggest?q=`: the top 8 matches (at least 2 characters), with the matched word prefixes as `[start, end)` ranges in UTF-16 units, so the browser can slice the string directly. Typo matches aren't highlighted.
- `GET /api/products/{slug}`: product details plus all offers sorted by price, with seller rating and stock. The cheapest offer in stock is marked "best price".
- `POST /api/cart/quote`: prices the browser's cart with current prices and stock, returning line totals, the total, `can_checkout` and a status per line (`ok`, `price_changed`, `low_stock`, `sold_out`, `unavailable`). The cart and checkout pages display it.
- `GET /api/lookups`: platforms, regions and genres for the filter panel.
- **All price maths is done by the backend** (discount percentages, line totals, totals). The frontend only formats and displays numbers the API gives it.
- The exact request and response shapes the frontend expects are listed in `frontend/README.md` and `frontend/src/api/types.ts`.

**Frontend**
- Header search box is available everywhere: debounced, arrow keys and Enter to choose a suggestion.
- `/store` and `/search` share one listing component.
- Filters and sort live in the URL, so back and forward work and links can be shared. Pages show loading skeletons and an empty state ("Did you mean…" using the top fuzzy hit).

## 3. Styling
- Take colors, type scale, spacing, radii, shadows and card or button styles from eneba.com using DevTools, and turn them into Tailwind theme tokens plus CSS variables.
- Build components to match: header with search, product card (cover, platform/region badges, price with discount), offer row, filter sidebar or drawer on mobile, buttons and footer.
- Mobile-first and responsive. Use a placeholder wordmark instead of Eneba's logo, and add a "demo project, not affiliated with Eneba" note in the footer.

## 4. Homepage blocks (meets the spec, less depth)
- `GET /api/homepage` returns `[{id, type, title, endpoint}]` from the `homepage_blocks` table, in order.
- `GET /api/blocks/{id}`: a `BlockProvider` interface (`Type() string; Fetch(ctx, config) (any, error)`) with a registry. Providers and their data sources:
  - `banner` → `banners` table
  - `best-sellers` → quantity sold in paid orders over the last 30 days; ties (and a new shop with no sales) fall back to `products.popularity`. **Changed from plan:** the fallback was seller `sales_count`, which ranks sellers, not products.
  - `deals` → discounted products, biggest discount first
  - `new-releases` → released products by release_date
  - The three product rails are `catalog.Store.List` with fixed queries and show only products in stock. `config` may set `limit`.
- **Frontend:** `BlockRenderer` maps each type to a component (`BannerCarousel`, `ProductRail`). Each block fetches its own data and has its own skeleton and error state. Unknown types are skipped.

## Auth
- `POST /api/auth/register` and `POST /api/auth/login`, `GET /api/me`.
- Passwords need at least 8 characters, and emails must be unique (case-insensitive).
- Passwords are hashed with argon2id (random 16-byte salt per hash) and stored as PHC strings, so the parameters can be raised later without breaking old hashes.
- Enumeration: every failed login is the same `401 invalid email or password`, and a login for an unknown email still runs one hash, so neither the message nor the response time reveals which emails exist. Registration can't hide it completely without email verification (a taken email can't be registered); its message doesn't confirm it, and it has the strictest rate limit.
- JWT (HS256): algorithm pinned, issuer, audience, expiry (24 h) and a non-future `iat` all required. No server-side revocation: a stolen token works until it expires.
- Rate limits (`httprate`, in memory, per instance). The client IP comes from `X-Forwarded-For` counted from the right (`TRUSTED_PROXY_HOPS`), never from client-supplied headers.

  | Route | Limit | Key |
  |---|---|---|
  | all browser routes | 300 / min | IP |
  | login | 10 / min | IP |
  | login | 5 / 15 min | email (existing or not) |
  | register | 5 / hour | IP |
  | place order | 10 / min | account |
  | pay | 10 / 10 min | account |

  An account can hold at most 3 unpaid orders, so it can't reserve all the stock.
- The per-email login limit lives in the login handler (`httprate.NewRateLimiter`), since the email is only known after the body is parsed.
- Argon2id runs behind a semaphore of 4 that respects the request context, so a burst of logins waits instead of exhausting memory.
- Frontend:
  - A Zustand store (`useAuth`, persisted to localStorage) holds the token and user, and the API client attaches the token. **Changed from plan:** a store instead of an `AuthProvider` context. localStorage is readable by any script on the page, so an XSS bug would leak the token; that is the price of the cookie-free cross-domain setup.
  - A `401` response signs the user out.
  - `RequireAuth` wraps `/checkout`, `/orders` and `/orders/:id` and redirects to `/login?next=`. The cart survives login.

## Neon free-tier budget (compute & transfer)
Neon's free plan caps **compute hours** (compute that stays awake uses up the monthly allowance) and **data transfer (egress)**. It also has a small storage cap. The exact numbers change, so check them on Neon's pricing page before deploying. Neon is the scarce resource, so treat it as **production only**.

**1. Never test against Neon**
- All development, `go test`, concurrency tests, Playwright and CI run against **local or CI Postgres** (docker-compose locally, a service container in GitHub Actions).
- A guard in the test helper calls `t.Fatal` if `DATABASE_URL` contains `neon.tech`. `cmd/seed` refuses to run against Neon unless `--allow-remote` is passed.
- Seed Neon **once**. The seed is idempotent and small: about 150 products and a few thousand keys, well under 50 MB.

**2. Let the compute go to sleep (scale-to-zero)**
- The 30-second expiry goroutine would keep Neon awake for as long as the API runs. So:
  - The interval is configurable through `REAPER_INTERVAL`, set to `0` (off) in production.
  - Production relies on the **lazy release** that runs before each reservation and each order read. There is no time-based polling.
- `/healthz` (Render's health check) **does not touch the database**. Don't use an uptime pinger that hits endpoints which use the database.
- Use the **pooled** Neon connection string (`-pooler` host). Configure `pgxpool` with `MinConns=0` and `MaxConnIdleTime` of about 1 minute, so no idle connection keeps the compute awake.
- The simulated payment webhook is delivered in the same process, so there is no extra polling. The frontend checks order status every 2 s while a payment is processing, then stops (a cap of 30 s).

**3. Keep transfer low**
- Select only the columns a response needs (no `SELECT *`).
- Paginate (`per_page` at most 48).
- Product descriptions are returned only by the details endpoint, not by listings.
- Cover images are **not** stored in Postgres, and not in the repo either. Products store only a URL, and the browser loads the image from Steam's or the Microsoft Store's CDN. The art belongs to its publishers; we link to it rather than host it. When the CSP is added, `img-src` must allow `shared.fastly.steamstatic.com` and `store-images.s-microsoft.com`.
- Small in-memory caches in the Go API: homepage layout and block data (60 s), listing stats (counts, facets, price range) for each filter combination (30 s), search suggestions (60 s), lookup tables (10 min). The caches keyed by user input hold at most 2,000 entries. Repeat page views then don't reach Neon at all.
- Frontend: autocomplete waits 250 ms after typing and needs at least 2 characters. TanStack Query keeps results for 30–60 s. Browser cache headers are set on catalog responses.

**4. Watch usage**
- Check the usage page in the Neon console when deploying and once more before submitting.
- If usage gets close to a limit, fall back to Render Postgres for the demo. The database URL is the only config that changes.

## Testing
- **Go:** `go test ./...` against a real Postgres, from docker-compose locally and a service container in CI.
  - **Checkout:** 20 goroutines racing for 5 keys → exactly 5 orders succeed, with no duplicate keys
  - Idempotent order creation; a repeated webhook is ignored
  - Declined payment and expiry release keys; an expired order rejects a late payment
  - A non-owner gets 404 for someone else's order
  - **Search:** "witcer" → The Witcher 3; "cyberpnk" → Cyberpunk 2077; a partial name like "elden" matches; facet counts are correct
  - Block providers
  - Also covered: the pending-order cap, concurrent pay requests charging once, the hold extension, mismatched webhook events, price integrity, rate limits that resist a spoofed `X-Forwarded-For`, config secrets, key encryption, and migrations rolling back cleanly
  - Database tests share one migrated pool (a goose advisory lock serializes migrations across test packages), and each test runs in a rolled-back transaction. Without Postgres they are skipped, unless `REQUIRE_DB=1`, which CI sets so that they fail instead.
- **Frontend:** Vitest + React Testing Library for the cart store, filter↔URL sync, pagination and BlockRenderer. One Playwright e2e test of the full purchase (stretch goal, not done).
- **GitHub Actions** (`.github/workflows/ci.yml`, on pushes to `main` and on pull requests), three jobs in parallel:
  - **Backend:** `gofmt` check, `go vet`, `go test -race` against a `postgres:17-alpine` service container (`REQUIRE_DB=1`), and `sqlc diff` (sqlc 1.30.0) to catch generated code that is out of date with the queries or migrations.
  - **Docker:** builds the production image that Render deploys (it is not pushed).
  - **Frontend:** `npm ci`, then lint (oxlint), typecheck, test and build, on Node 24.

## Known limitations
These are accepted for the demo, but they are where reliability or scaling breaks first.

- **One instance only.** Rate limits, the per-email login limiter, the caches and the simulated gateway's idempotency memory all live in process memory. A second API instance would weaken every limit (each instance counts separately) and could serve stale cache entries. Moving to several instances needs a shared store (Postgres or Redis) for these first.
- **Lost webhooks aren't recovered.** The simulated gateway keeps events in memory, retries for about 14 s and drops pending events on shutdown. If the API restarts while a payment is processing, the order stays "processing" until the 10-minute hold runs out and then expires. If that payment had succeeded, the customer would have been charged without getting a key. Nothing asks the gateway for a payment's status, and "refund needed" cases exist only in the logs. The frontend stops polling after 30 s.
- **Expiry runs on reads.** `ReleaseExpired` sweeps the whole database before every order read, including the order page's 2-second polling, so reads write. If the sweep fails, the read fails too.
- **The listing cost grows with the catalog.** Every uncached listing computes each matching product's cheapest in-stock offer with a `LATERAL` subquery and an `EXISTS` on `license_keys`. That's fine at about 150 products, but large catalogs would need a stored per-offer stock count.
- **No request coalescing in the cache.** Simultaneous misses for the same key (for example the homepage blocks right after Render wakes up) each query the database.
- **The frontend's API types are hand-written**, so a change to a Go response isn't caught until the UI breaks.

## 7-day schedule
1. Scaffold the repo, docker-compose Postgres, goose migrations, sqlc, seed data, Vite app shell with tokens
2. Catalog and product endpoints, Store page and product page (basic versions), auth
3. **Checkout in depth:** reservation, simulated gateway with webhook, expiry reaper, key encryption, orders UI, concurrency tests
4. **Search & catalog in depth:** SearchService, facets, suggest, URL-synced filters, search tests
5. **Styling pass:** tokens, components, responsive layout, loading and empty states
6. Homepage blocks (providers and renderer), remaining tests, CI
7. Deploy (Neon, Render, Vercel), README with scope justification, check the conversation log against the `/export` transcripts

## Verification
- **Locally:** `docker compose up -d db`, `go run ./cmd/seed`, `go run ./cmd/api`, `npm run dev`. Then run `go test ./...` and `npm test`.
- **Manual end-to-end walkthrough:**
  - Search "witcer" from the header and open the product.
  - Compare offers and add the cheapest one to the cart.
  - Checking out while signed out redirects to login.
  - Pay with 4242: the processing screen, then the key is shown on the order page and appears in order history.
  - Pay with the declining card: an error appears and the stock count comes back.
  - Leave an order unpaid for 15 minutes: it expires.
  - Disable a `homepage_blocks` row: that block disappears with no frontend change.
  - Store filters update the URL and their counts.
- Run the same walkthrough on the deployed URLs, **once**, by hand. No automated or load tests against Neon. *(At deploy time, 2026-12-10, two short scripted API runs were made against production instead: one purchase, then a 26-check pass covering CORS, catalog, auth, a declined and a successful payment. The test account and orders were then deleted and the keys released; see "Resetting test data" in `deploy.md`.)* Afterwards, check that the Neon compute goes to sleep (status "Idle" in the console) once traffic stops.

## Housekeeping
- After plan approval:
  - Add this session's exchanges, including the Go and priority correction, to `docs/ai-conversation-log.md`.
  - Save the stack and priority decisions to memory.
- `git init` and commit only when you ask.
