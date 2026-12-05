# Frontend (React + TypeScript)

Vite, React 19, React Router, TanStack Query, Zustand (cart and auth) and Tailwind CSS v4.
Design: [`../docs/architecture.md`](../docs/architecture.md).

## Run locally

```sh
# backend first (see ../backend/README.md): docker compose up -d db; go run ./cmd/api
cd frontend
npm install
npm run dev        # http://localhost:5173, /api is proxied to http://localhost:8080
```

| Command | What it does |
|---|---|
| `npm run dev` | Dev server with the `/api` proxy |
| `npm test` | Vitest: filters↔URL, cart store, BlockRenderer, pagination |
| `npm run typecheck` | `tsc -b` |
| `npm run lint` | oxlint |
| `npm run build` | Typecheck and production build to `dist/` |

In production set `VITE_API_URL` to the API's URL (see `.env.example`).

## Layout

```
src/
  api/          client.ts (fetch, ApiError, bearer token, 401 → sign out), types.ts (API contract), queries.ts (TanStack hooks)
  auth/         token store, RequireAuth (redirects to /login?next=)
  cart/         persisted cart store, idempotency key for checkout
  components/   Layout (header, nav, footer), SearchBox, ProductCard, CoverArt, Price, States, icons
  features/
    home/       HomePage, BlockRenderer + BannerCarousel / ProductRail
    store/      StorePage (/store and /search), FilterPanel, Pagination, useStoreFilters (URL is the state)
    product/    ProductPage with the offer comparison
    cart/       CartPage
    checkout/   CheckoutPage: live stock check, places the order (reserves keys)
    orders/     OrderPage (countdown, payment, processing poll, key reveal), OrdersPage, PaymentForm
    auth/       Login and register
  lib/          filters (URL ↔ filters ↔ API query), formatting, useDebounced
  index.css     Tailwind theme tokens (Eneba-inspired colors) and component classes
```

## API contract

`src/api/types.ts` is written by hand and matches the Go API (endpoint list in `../backend/README.md`).
Once `backend/openapi.yaml` exists, generate the types with `openapi-typescript` instead.

Contract details:

- Facet filters are comma separated (`platform=steam,gog`). `price_min`/`price_max` are whole euros.
- `GET /api/products` also returns `did_you_mean` (top fuzzy hit when nothing matched).
- Suggestions carry `highlight`: `[start, end)` character ranges of the name.
- The frontend does **no price maths**: discounts (`discount_percent`), line totals and totals all come from the API.
  The cart and checkout pages show `POST /api/cart/quote`; order pages show `line_total_cents` and `total_cents`.
- `POST /api/orders` returns 409 with `details: {items: [{offer_id, requested, available}]}` when stock is short.
- `POST /api/orders/{id}/pay` takes `{card_number, expiry, cvc}`. While the webhook is pending, the order stays
  `pending` with `payment_ref` set; the order page polls every 2 s for at most 30 s.
- A failed order may carry `failure_reason` (e.g. "Card declined").

## Neon budget on the frontend

Search suggestions wait 250 ms and need 2 characters. Query results are cached for 30 s, with no refetch on window focus.
4xx responses are never retried, and order polling stops after 30 s.
