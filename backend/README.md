# Backend (Go)

REST API for the marketplace. Design: [`../docs/architecture.md`](../docs/architecture.md).

## Run locally

```sh
docker compose up -d db          # from the repo root: Postgres 17 on :5432 (+ eneba_test database)
cd backend
go run ./cmd/seed                # migrate + load demo data (no-op if already seeded)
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

## Endpoints so far

| Method | Path | Notes |
|---|---|---|
| GET | `/healthz` | Liveness for Render. Does not touch the database |
| GET | `/api/lookups` | Platforms, regions and genres for the store filters (cached 10 min) |

## Layout

```
cmd/api          server wiring, graceful shutdown
cmd/seed         deterministic demo data (refuses Neon without --allow-remote)
internal/config  env settings; secrets required when APP_ENV=production
internal/db      pgx pool (Neon-friendly: MinConns=0), migrations, sqlc code + queries/, error helpers
internal/dbtest  migrated pool / rolled-back transaction for tests (local DB only)
internal/httpapi router and middleware
internal/httpx   JSON responses and errors
internal/catalog lookups (products and offers next)
internal/keys    AES-256-GCM encryption of license key codes
internal/search  text normalization for trigram search
internal/cache   small in-memory TTL cache
migrations       goose SQL
```
