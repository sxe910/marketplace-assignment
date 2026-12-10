# Eneba-style game key marketplace

A marketplace for digital game keys in the style of eneba.com, built for the Eneba Internship Assignment: a store with filters and typo-tolerant search, product pages that compare several sellers' offers, homepage blocks fed by the backend, and a checkout that reserves real (encrypted) license keys, takes a simulated payment and delivers the key.

**Live:** https://marketplace-assignment-dun.vercel.app
(API: https://eneba-api-4va5.onrender.com. It runs on Render's free tier and sleeps when idle, so the first load can take up to a minute.)

**Try it:** search "witchr" (typo on purpose), open a product, compare offers, add one to the cart, sign up and pay with `4242 4242 4242 4242` (any future expiry, any CVC). The key appears on the order page. `4000 0000 0000 0002` is declined and the stock comes back.

## Stack
| Part | Tech | Hosting |
|---|---|---|
| Frontend | React 19 + TypeScript, Vite, React Router, TanStack Query, Zustand, Tailwind v4 | Vercel |
| Backend | Go, chi, pgx + sqlc, goose migrations, JWT + argon2id | Render (Docker) |
| Database | PostgreSQL with `pg_trgm` | Neon |

## Scope
The brief says a few features done in depth beat many done minimally, so depth was spent in this order:

1. **Checkout & keys (deepest):** keys reserved with row locks (`FOR UPDATE SKIP LOCKED`) so two buyers never get the same key, a 15-minute hold that expires on its own, idempotent order creation, a simulated gateway that confirms by HMAC-signed webhook, AES-256-GCM encrypted key codes, and concurrency tests.
2. **Search & catalog:** trigram fuzzy search and suggestions, filters and facet counts kept in the URL, sorting, pagination.
3. **Styling:** Eneba's dark theme, tokens and responsive layout.
4. **Homepage blocks:** the layout and each block's data come from the database; the frontend only renders them.

Everything else in the brief is covered at a simpler level. Known gaps and trade-offs are listed under "Known limitations" in [`docs/architecture.md`](docs/architecture.md).

## Run locally
Needs Docker, Go and Node.

```sh
docker compose up -d db                 # Postgres on :5432
cd backend && go run ./cmd/seed         # migrate + demo data
go run ./cmd/api                        # http://localhost:8080
cd ../frontend && npm install && npm run dev   # http://localhost:5173
```

No `.env` is needed for development. Tests: `go test ./...` in `backend/`, `npm test` in `frontend/`. CI runs both on every push.

## Docs
- [`docs/architecture.md`](docs/architecture.md): design, data model, decisions, Neon free-tier budget, known limitations
- [`docs/deploy.md`](docs/deploy.md): how the live site is deployed and checked
- [`backend/README.md`](backend/README.md): API endpoints and commands
- [`frontend/README.md`](frontend/README.md): frontend structure and commands
