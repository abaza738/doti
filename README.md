# doti

A personal work tracker: what you did, what you owe people, what they owe you, your goals, and evidence for your next review.

## Features

- Now: tasks for today with start, pause, park and finish, time per task, and clock in/out
- Finished tasks go in the log, and a log entry can be reopened as a task
- Focus: a full-screen page with the clock, timer, current and next task
- Daily log with people, tags, filters, a 12-week heatmap and a workday streak
- People and commitments in both directions, with due dates, overdue badges and 1:1 prep
- Goals with monthly check-ins, a stale-goal warning and drag or keyboard reordering
- Review evidence (wins) linked to goals and log entries, copy as text, Markdown export
- Weekly review in 6 steps, with history
- Global search, command palette (`Ctrl K`), keyboard shortcuts (press `?`), undo on delete
- Live sync across devices over server-sent events
- Reminder emails: weekly review and daily digest
- Export as JSON or CSV, import from JSON, delete account
- Google sign-in, open to anyone or limited to an email allowlist
- Admin page with usage totals, for one account (`ADMIN_EMAIL`)

## Stack

- Frontend: Nuxt 4 SPA, Tailwind, reka-ui, Pinia, Zod. Served by Caddy.
- Backend: Go `net/http`, pgx + sqlc, goose migrations, Postgres 16.
- Hosting: Docker Compose behind a Cloudflare Tunnel.

## Installation

Requirements: Go 1.27, Node 24, pnpm 10, Docker.

1. Start Postgres and the API on `localhost:8080` (restarts on code changes):
   ```sh
   cp backend/.env.example backend/.env   # set ALLOWED_EMAILS and the OAuth apps
   docker compose -f deploy/docker-compose.dev.yml up --watch
   ```
2. Start the frontend on `localhost:3000`:
   ```sh
   cd frontend
   cp .env.example .env
   pnpm install
   pnpm dev
   ```
3. Optional sample data for the first `ALLOWED_EMAILS` entry:
   ```sh
   docker compose -f deploy/docker-compose.dev.yml exec api go run ./cmd/seed
   ```

## Usage

Open `http://localhost:3000` and sign in with Google.

To skip OAuth locally, set `APP_ENV=test` in `backend/.env`. This turns on `POST /auth/test-login` with `{"email": "..."}`. Never use it in production.

## Configuration

Every variable is explained in its `.env.example`:

- `backend/.env.example`: API settings for local development
- `frontend/.env.example`: `NUXT_PUBLIC_API_BASE`, the API URL
- `deploy/.env.example`: production settings for the server

### Google OAuth

1. In [Cloud Console](https://console.cloud.google.com/apis/credentials), create an OAuth client ID, type "Web application".
2. Add the redirect URIs:
   - Dev: `http://localhost:8080/auth/google/callback`
   - Prod: `https://doti.example.com/auth/google/callback`
3. Put the ID and secret in `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`.

## Testing

```sh
cd backend && make test        # unit + integration (testcontainers, needs Docker)
cd frontend && pnpm typecheck && pnpm lint && pnpm test
```

End-to-end tests run against the full stack in Docker (Postgres, the API, the site and Mailpit for email):

```sh
docker compose -f deploy/docker-compose.e2e.yml up -d --build --wait
cd frontend && pnpm e2e
docker compose -f ../deploy/docker-compose.e2e.yml down -v
```

## Deployment

Everything runs in Docker on one server. A Cloudflare Tunnel connects it to the domain, so no port has to be open.

1. In Cloudflare, create a tunnel (Zero Trust > Networks > Tunnels) and copy its token.
2. Add a public hostname to the tunnel: `doti.example.com`, service `http://web:80`.
3. Copy `deploy/` to `/opt/doti` on the server.
4. Fill `/opt/doti/.env` from `deploy/.env.example`.
5. Start it:
   ```sh
   docker compose up -d
   ```

CI pushes the images to `ghcr.io/<owner>/doti-api` and `ghcr.io/<owner>/doti-web` on every push to `master`. For a fork, set `REGISTRY=ghcr.io/<owner>` in `.env`. To update the server:

```sh
cd deploy && DEPLOY_HOST=root@your-server ./deploy.sh
```

If a GHCR package is private, run `docker login ghcr.io` on the server once.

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
docker compose exec -T db pg_restore -U doti -d doti --clean --if-exists < backups/daily/doti-2026-12-11.dump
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

## License

GPL-3.0. See [LICENSE](LICENSE).
