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

The spec says "a few features done in depth beat many done minimally". The project folder is empty, so there is no existing code to reuse.

**Priority order (decided by the user):**
1. Checkout & keys
2. Search & catalog
3. Styling
4. Homepage blocks

Every part still meets the spec. Items lower in the list get less depth.

## Stack decisions
| Area | Choice | Why |
|---|---|---|
| Backend | **Go 1.23**, chi v5 router, REST, a hand-written `openapi.yaml` | chi is small and standard and has good middleware (CORS, request ID, rate limiting via `httprate`) |
| Database access | **pgx/v5 + sqlc** for typed queries; the dynamic catalog query is assembled by hand in `internal/catalog/list.go`, always with positional parameters | No ORM: the SQL is explicit and easy to explain. (Squirrel was planned, but the facet query is one CTE with per-filter flags, which plain SQL expresses more clearly) |
| Migrations | **goose**, embedded and run at startup; `cmd/seed` loads the demo data | One binary and one deploy step |
| Database | **PostgreSQL + `pg_trgm`** | Row locking for key reservation, plus trigram fuzzy search |
| Auth | **argon2id** password hashes (32 MiB, t=2, p=1; at most 4 at once) plus **JWT** (HS256, 24 h) in the `Authorization: Bearer` header | argon2id is OWASP's first choice and memory-hard; the concurrency cap keeps it within Render's 512 MB. JWTs are stateless and work across the Vercel→Render domains without cookie or CSRF problems |
| Frontend | React + TS + Vite, React Router, TanStack Query, Zustand (cart), Tailwind with Eneba tokens; API types generated from OpenAPI with `openapi-typescript` | The frontend's types match the Go API |
| Hosting | **Vercel** (frontend), **Render Docker** (API, distroless image), **Neon** (Postgres) | All free tiers |

## Repository layout
```
/backend
  cmd/api/main.go          wiring, config, graceful shutdown, background reaper
  cmd/seed/main.go         demo data
  internal/config
  internal/httpapi         router, middleware (auth, CORS, logging, recover), JSON errors
  internal/auth            register/login, JWT, password hashing
  internal/catalog         products, offers, ProductQuery + facets
  internal/search          SearchService (normalize, trigram ranking, suggest)
  internal/checkout        CheckoutService, order state machine, reservation reaper
  internal/payment         Gateway interface, SimulatedGateway, webhook signer
  internal/keys            AES-GCM encryption of key codes
  internal/homepage        BlockProvider interface + registry + providers
  internal/db              sqlc generated code, queries/*.sql
  migrations/*.sql
  openapi.yaml, Dockerfile, sqlc.yaml
/frontend                  Vite React TS app
/docs                      ai-conversation-log.md, transcripts/, architecture.md, decisions.md
docker-compose.yml         postgres + api for local dev
README.md                  setup, scope justification, live URLs
```
Each `internal/*` package keeps the same three layers: handler (HTTP) → service (business rules) → queries (sqlc). Each service depends on an interface, which makes it easy to test.

## Data model
- `platforms`, `regions`, `genres` (lookup tables); `product_genres` links products to genres
- `products`: id, slug, name, name_normalized (GIN trigram index), description, type (game, gift card, DLC), platform_id, region_id, cover_url, release_date
- `sellers`: name, rating, sales_count
- `offers`: product_id, seller_id, price_cents, original_price_cents, currency
- `license_keys`: offer_id, code_encrypted, status (`available`, `reserved`, `sold`), reserved_by_order_id, reserved_until, sold_order_item_id, revealed_at
  - Stock is a count of `available` keys, kept in a view or a cached column
- `users`: id, email (unique, citext), password_hash, created_at
- `orders`: user_id, status, total_cents, currency, idempotency_key (unique per user), payment_ref, expires_at, paid_at
- `order_items`: order_id, offer_id, unit_price_cents, quantity
- `payment_events`: provider_event_id (unique), order_id, type, payload, received_at. Recording each event makes repeated webhook calls safe.
- `banners`, `homepage_blocks` (position, type, title, config JSONB, enabled)

**Seed data:** about 150 products, 6 sellers, 2–5 offers per product, keys for each offer. A few offers get only 1–2 keys so the out-of-stock case can be shown. Covers use placeholder or generated art.

## 1. Checkout & keys (deepest)
**Order states:** `pending` → `paid` | `failed` | `expired`. Every change is guarded in SQL (`UPDATE … WHERE status='pending'`), so a duplicate request can't move an order twice.

**`POST /api/orders`** (needs sign-in and an `Idempotency-Key` header)
1. If the user already sent this key, return the existing order.
2. In one transaction:
   - Re-price every item from the database (prices from the client are ignored).
   - For each item: `SELECT id FROM license_keys WHERE offer_id=$1 AND status='available' ORDER BY id LIMIT $2 FOR UPDATE SKIP LOCKED`.
   - If fewer keys come back than requested, roll back and return `409` with a per-item stock report.
   - Otherwise mark the keys `reserved` (with order id and `reserved_until = now()+15m`), then insert the order and its items.
3. Respond with the order, total and expiry time. The frontend shows a countdown.

**`POST /api/orders/{id}/pay`**: calls `Gateway.CreatePayment` and returns `{payment_ref, status}`.
- The `SimulatedGateway` works like a real provider: test card `4242…` succeeds, `4000…0002` is declined, and `4000…9995` fails for insufficient funds.
- The result arrives **asynchronously** as a signed webhook. The gateway posts an HMAC-SHA256 signed event to `/api/payments/webhook` after a short delay.

**`POST /api/payments/webhook`**
- Check the signature and record the event id. A repeated event is acknowledged and ignored.
- Succeeded: in one transaction, mark the keys `sold` and the order `paid`.
- Failed: release the keys back to `available` and mark the order `failed`.
- A payment that arrives after the order expired is rejected and logged. A real system would refund it.

**Expiry:** a goroutine runs every 30 s and releases reservations that have run out, marking their orders `expired`. The same release also runs lazily before each reservation, because Render's free tier sleeps and the goroutine may not run.

**Keys:**
- Codes are encrypted at rest with AES-GCM; the encryption key comes from an environment variable.
- They are only decrypted for `GET /api/orders/{id}`, when the caller owns the order and it is paid. The first time a key is shown, `revealed_at` is set.
- `GET /api/orders` lists the user's order history.

**Frontend:** cart → checkout summary (with live stock check) → payment form → "processing" screen that polls the order status → order page that reveals the keys (with copy-to-clipboard).

**Stretch goal:** a `StripeGateway` (test mode) behind the same interface.

## 2. Search & catalog
**`SearchService`**
- Normalize the text: lowercase, strip accents and punctuation, collapse whitespace.
- A product matches if any of these hold:
  - `name_normalized ILIKE '%'||q||'%'` (partial names)
  - `q <% name_normalized` (typos). This is the operator form of `word_similarity(q, name_normalized) >= threshold`; only the operator can use the trigram index. The migration sets `pg_trgm.word_similarity_threshold = 0.3` for the database, because the default 0.6 is too strict ("witcer" would match nothing).
  - prefix match on any word
- Score = 3·prefix + 2·word_similarity + similarity + small popularity boost.

**Endpoints**
- `GET /api/products?q=&platform=&region=&type=&genre=&price_min=&price_max=&in_stock=&sort=relevance|price_asc|price_desc|newest|popular|discount&page=&per_page=` returns:
  - items with lowest price, offer count and discount
  - **facet counts**: each facet is counted with every other filter applied (the usual faceted-search behavior)
  - price range and pagination meta
- `GET /api/search/suggest?q=`: the top 8 matches, with the matched part highlighted
- `GET /api/products/{slug}`: product details plus all offers sorted by price, with seller rating and stock. The cheapest offer is marked "best price".
- `POST /api/cart/quote`: prices the browser's cart with current prices and stock, returning line totals, the total and a status per line. The cart and checkout pages display it.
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
  - `best-sellers` → aggregate of paid `order_items`, falling back to seller sales_count
  - `deals` → offers with the biggest discount
  - `new-releases` → products by release_date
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
- Frontend:
  - `AuthProvider` stores the token and the API client attaches it.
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
- Cover images are **not** stored in Postgres. They are static files or URLs served from Vercel's CDN.
- Small in-memory caches in the Go API: homepage layout and block data (60 s), facet counts for each filter combination (30 s), lookup tables (10 min). Repeat page views then don't reach Neon at all.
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
- **Frontend:** Vitest + React Testing Library for the cart store, filter↔URL sync and BlockRenderer. One Playwright e2e test of the full purchase (stretch goal).
- **GitHub Actions:** `go vet`, `go test`, `sqlc diff`, and frontend lint, typecheck and test.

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
- Run the same walkthrough on the deployed URLs, **once**, by hand. No automated or load tests against Neon. Afterwards, check that the Neon compute goes to sleep (status "Idle" in the console) once traffic stops.

## Housekeeping
- After plan approval:
  - Add this session's exchanges, including the Go and priority correction, to `docs/ai-conversation-log.md`.
  - Save the stack and priority decisions to memory.
- `git init` and commit only when you ask.
