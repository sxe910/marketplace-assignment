# Deploying (Neon + Render + Vercel)

**Live since 2026-12-10**

| Part | Where | URL |
|---|---|---|
| Frontend | Vercel project `marketplace-assignment`, Root Directory `frontend` | https://marketplace-assignment-dun.vercel.app |
| API | Render web service `eneba-api` (free, Docker, Frankfurt), from `render.yaml` | https://eneba-api-4va5.onrender.com |
| Database | Neon project `mute-breeze-00021540`, branch `production` (AWS eu-central-1, Postgres 18, Free plan) | – |

All three are free tiers. Render and Vercel redeploy on every push to `main` (Render only when `backend/**` changes). The order below matters because each step needs a URL from the one before it.

## 1. Neon (Postgres)
1. Create (or pick) a project in **AWS Europe Central 1 (Frankfurt)**, next to the Render region.
2. Link it from the repo root. `--no-config` skips `neon.ts` and the `@neon/*` npm packages, which the Go API doesn't use:
   ```sh
   neon login
   neon init -y --agent claude-code --org-id <org-id> --project-id <project-id> --no-config
   ```
   This writes `.neon` and the connection strings to `.env.local` (both gitignored). `DATABASE_URL` is the **pooled** one (host contains `-pooler`), which is what the API needs.
3. Generate the license-key encryption key **once** and keep it (password manager): the seed and the API must use the same one.
   ```sh
   openssl rand -base64 32
   ```
4. Seed once from your machine (migrations run first, automatically). The JWT and webhook secrets only satisfy production config validation; the seed doesn't use them.
   ```sh
   cd backend
   set -a; . ../.env.local; set +a
   APP_ENV=production KEY_ENCRYPTION_KEY='<key>' \
   JWT_SECRET=$(openssl rand -base64 32) WEBHOOK_SECRET=$(openssl rand -base64 32) \
   go run ./cmd/seed --allow-remote
   ```

## 2. Render (Go API)
1. New → **Blueprint** → this repository. It reads `render.yaml`.
2. Enter `DATABASE_URL` (pooled, from `.env.local`), `KEY_ENCRYPTION_KEY` (the seed's) and, for now, `CORS_ORIGINS=http://localhost:5173`. Render generates `JWT_SECRET` and `WEBHOOK_SECRET`; `TRUSTED_PROXY_HOPS=3` comes from the Blueprint.
3. Check `https://<service>.onrender.com/healthz` and `/api/homepage`.

The free instance sleeps after ~15 minutes idle; the first request after that takes up to a minute.

## 3. Vercel (frontend)
1. Import the repository with **Root Directory `frontend`** (Vite is detected). Or from the repo root: `vercel link --yes --project <name>`.
2. Set `VITE_API_URL=https://<service>.onrender.com` (no trailing slash) for Production and Preview: `printf %s <url> | vercel env add VITE_API_URL production`.
3. Vite bakes the value into the bundle, so redeploy after changing it: `vercel redeploy <production-url> --environment production`.

`frontend/vercel.json` rewrites every path to `index.html` so deep links work.

## 4. Connect and verify
1. In Render set `CORS_ORIGINS=https://<project>.vercel.app`. Render redeploys.
2. Walk through the site: search, product page, register, pay with `4242 4242 4242 4242`, see the key.
3. **Client IP:** in Render → Logs, a request line's `ip` must be your own public IP. The `xff` field shows the whole `X-Forwarded-For` chain; `TRUSTED_PROXY_HOPS` is your IP's position counted from the right. On Render (checked 2026-12-10) the chain ends `<client>, <Cloudflare edge>, <internal 10.x proxy>`, so it is **3**. Too low lets one proxy IP stand for every visitor (they share all rate limits); too high gives an empty IP.
4. Check Neon's usage page (see "Neon free-tier budget" in `architecture.md`).

## Resetting test data
Removes all accounts and orders and makes every key available again, keeping the catalog. Run against `DATABASE_URL_UNPOOLED` (from `.env.local`) with any `psql`, e.g. `docker run --rm -i -e DATABASE_URL_UNPOOLED postgres:18-alpine sh -c 'psql "$DATABASE_URL_UNPOOLED"' < reset.sql`:
```sql
BEGIN;
UPDATE license_keys SET status = 'available', order_id = NULL, order_item_id = NULL, reserved_until = NULL, revealed_at = NULL
 WHERE status <> 'available' OR revealed_at IS NOT NULL;
DELETE FROM payment_events;
DELETE FROM orders;  -- order_items cascade
DELETE FROM users;
ALTER TABLE users ALTER COLUMN id RESTART WITH 1;
ALTER TABLE order_items ALTER COLUMN id RESTART WITH 1;
ALTER TABLE payment_events ALTER COLUMN id RESTART WITH 1;
COMMIT;
```
Don't use `TRUNCATE orders … CASCADE`: `license_keys` references `orders`, so it would wipe the keys too. A full reseed (`go run ./cmd/seed --reset --allow-remote`) also works but replaces every key.
