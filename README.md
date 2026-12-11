# Work Ledger

A personal work tracker for one person: what you did, what you owe people, what they owe you, your goals, and evidence for your next review.

## Features

- Daily log with people, tags, filters, a 12-week heatmap and a workday streak
- People and commitments in both directions, with due dates, overdue badges and 1:1 prep
- Goals with monthly check-ins, a stale-goal warning and drag or keyboard reordering
- Review evidence (wins) linked to goals and log entries, copy as text, Markdown export
- Weekly review in 6 steps, with history
- Global search, keyboard shortcuts (press `?`), undo on delete
- Live sync across devices over server-sent events
- Reminder emails: weekly review and daily digest
- Export as JSON or CSV, import from JSON, delete account
- Google and GitHub sign-in, limited to an email allowlist

## Stack

- Frontend: Nuxt 3 SPA, Tailwind, reka-ui, Pinia, Zod. Hosted on Cloudflare Pages.
- Backend: Go `net/http`, pgx + sqlc, goose migrations, Postgres 16. Runs in Docker behind Caddy.

## Installation

Requirements: Go 1.27, Node 24, pnpm 10, Docker.

1. Start Postgres:
   ```sh
   docker compose -f deploy/docker-compose.dev.yml up -d
   ```
2. Start the API on `localhost:8080`:
   ```sh
   cd backend
   cp .env.example .env   # set ALLOWED_EMAILS and the OAuth apps
   make dev
   ```
3. Start the frontend on `localhost:3000`:
   ```sh
   cd frontend
   cp .env.example .env
   pnpm install
   pnpm dev
   ```
4. Optional sample data for the first `ALLOWED_EMAILS` entry:
   ```sh
   cd backend && make seed
   ```

## Usage

Open `http://localhost:3000` and sign in with Google or GitHub.

To skip OAuth locally, set `APP_ENV=test` in `backend/.env`. This turns on `POST /auth/test-login` with `{"email": "..."}`. Never use it in production.

## Configuration

Every variable is explained in its `.env.example`:

- `backend/.env.example`: API settings for local development
- `frontend/.env.example`: `NUXT_PUBLIC_API_BASE`, the API URL
- `deploy/.env.example`: production settings for the server

### OAuth apps

Create one app per provider, for development and for production.

- Google: [Cloud Console](https://console.cloud.google.com/apis/credentials), OAuth client ID, type "Web application"
  - Redirect URI: `http://localhost:8080/auth/google/callback` (dev), `https://api.example.com/auth/google/callback` (prod)
- GitHub: [Developer settings](https://github.com/settings/developers), OAuth App
  - Callback URL: `http://localhost:8080/auth/github/callback` (dev), `https://api.example.com/auth/github/callback` (prod)
  - The app reads the primary verified email, so the `user:email` scope is requested.

Put the IDs and secrets in `GOOGLE_*` and `GITHUB_*`. Leave a pair empty to hide that provider.

## Testing

```sh
cd backend && make test        # unit + integration (testcontainers, needs Docker)
cd frontend && pnpm typecheck && pnpm lint && pnpm test
```

End-to-end tests run against the full stack in Docker (Postgres, the API and Mailpit for email):

```sh
docker compose -f deploy/docker-compose.e2e.yml up -d --build --wait
cd frontend
NUXT_PUBLIC_API_BASE=http://localhost:8080 pnpm generate
npx serve -s .output/public -l 3000 &
pnpm e2e
docker compose -f ../deploy/docker-compose.e2e.yml down -v
```

## Deployment

### Frontend (Cloudflare Pages)

Connect the repository in Pages with these build settings:

| Setting | Value |
| --- | --- |
| Root directory | `frontend` |
| Build command | `pnpm generate` |
| Output directory | `.output/public` |
| Env: `NUXT_PUBLIC_API_BASE` | `https://api.example.com` |
| Env: `NODE_VERSION` | `24` |

The build writes `_redirects` (SPA fallback) and `_headers` (CSP with `connect-src` set to the API). Add the custom domain, for example `ledger.example.com`.

### Backend (server)

1. Point DNS for `api.example.com` at the server.
2. Copy `deploy/` to `/opt/ledger` on the server.
3. Fill `/opt/ledger/.env` from `deploy/.env.example`.
4. Start it:
   ```sh
   docker compose up -d
   ```

Caddy gets the certificate on first start. CI pushes the API image to `ghcr.io/<owner>/work-ledger-api` on every push to `main`. To update the server:

```sh
cd deploy && DEPLOY_HOST=root@your-server ./deploy.sh
```

If the GHCR package is private, run `docker login ghcr.io` on the server once.

## Backups

The `backup` service runs `pg_dump` every night at `BACKUP_HOUR` (UTC) into `deploy/backups/`:

- `daily/`: last 14 days
- `weekly/`: last 8 Sundays
- Off-site copy: set `BACKUP_REMOTE` and the `RCLONE_CONFIG_*` variables (S3 or Hetzner Storage Box). Off by default.

Take a backup now:

```sh
docker compose run --rm --entrypoint sh backup /backup.sh now
```

Restore a dump (replaces the current data):

```sh
docker compose stop api
docker compose exec -T db pg_restore -U ledger -d ledger --clean --if-exists < backups/daily/ledger-2026-12-11.dump
docker compose start api
```

## Notes

Choices made where the spec left room:

- `log_entry_people` is a plain join table: no id, user_id or timestamps. Ownership is checked through both sides.
- A log entry can have at most one live win. "Save as win" shows "Saved as win" after that.
- "Since your last 1:1" uses the latest earlier log entry with that person tagged `1:1`. Without one, the prep covers 30 days.
- The commitments filter "Done" shows done and dropped items.
- Deleted rows are kept for 30 days (so Undo works), then purged nightly.
- Deleting a goal unlinks its wins. Undo links them again.
- The scheduler is a one-minute ticker, not a cron library.
- List cursors are opaque offsets.
