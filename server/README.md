# Kairso — Server

The backend for **Kairso**, a platform for managing workspaces, projects, KPIs, attendance and initiatives for teams. This is the `server/` folder of the [Kairso monorepo](../README.md): the Go API server: a REST API, a realtime WebSocket hub, and database migrations.

- 🌐 Website & docs: **https://kairso.com** (see the [Install & self-host guide](https://kairso.com/install))
- 🚀 Hosted app: **https://app.kairso.com**
- 🧩 Web front end: **[`web/`](../web)** — the other half of the stack
- 🐳 Image: **[`alexcao194/kairso`](https://hub.docker.com/r/alexcao194/kairso)** — all-in-one (web + API), multi-arch `amd64` + `arm64`

## Stack

| | |
|---|---|
| Language | Go 1.25 |
| HTTP | standard library `net/http` (Go 1.22+ routing) |
| Database | PostgreSQL 15+ via [pgx](https://github.com/jackc/pgx) + [sqlc](https://sqlc.dev) |
| Migrations | [goose](https://github.com/pressly/goose) (embedded, auto-applied on boot) |
| Cache / pub-sub | Redis |
| Object storage | S3-compatible (MinIO, AWS S3, Cloudflare R2, Backblaze B2…) |
| Auth | Email and password (argon2id); Google/Apple through Firebase (optional) |
| Realtime | WebSocket (`/ws`) |
| API docs | Swagger at `/swagger/` |

The server listens on `:8080`.

---

## Run from source (development)

### Prerequisites
- [Go 1.25+](https://go.dev/dl/)
- Docker + Docker Compose
- Optional: a **Firebase project** (service-account JSON) for Google/Apple sign-in and push
- Dev tools (optional, for codegen): [`sqlc`](https://docs.sqlc.dev/en/latest/overview/install.html), [`goose`](https://github.com/pressly/goose#install), [`swag`](https://github.com/swaggo/swag#getting-started), [`air`](https://github.com/air-verse/air)

### Quickest path — full dev stack in Docker
Spins up PostgreSQL, Redis, MinIO, the app (with hot-reload via `air`) and nginx:

```bash
make dev        # build + start everything
make log        # tail the app logs
make dev-down   # stop everything
```

### Manual — run the Go process directly
With PostgreSQL, Redis and MinIO already running locally:

```bash
# 1. Create a .env (the Makefile loads it automatically)
#    set DB_*, REDIS_*, MINIO_*, JWT_SECRET, APP_TOKEN_SECRET (FIREBASE_CREDENTIALS_PATH is optional)
# 2. Apply migrations
make migrate-up
# 3. Run (hot-reload)
air
#    …or a plain run
go run ./cmd/server
```

Open http://localhost:8080/swagger/ for the API explorer.

### Make targets

| Target | Does |
|---|---|
| `make dev` / `make dev-down` | Start / stop the full dev stack (Docker) |
| `make log` | Tail app logs |
| `make migrate-up` / `migrate-down` / `migrate-status` | Run goose migrations |
| `make migrate-create name=<x>` | New migration file |
| `make sqlc` | Regenerate type-safe DB code from `db/queries` |
| `make swagger` | Regenerate `docs/swagger.json` from handler annotations |
| `make build` | Compile to `tmp/server` |
| `make tidy` | `go mod tidy` |

### Key environment variables

| Variable | Purpose |
|---|---|
| `DB_HOST` `DB_PORT` `DB_NAME` `DB_USER` `DB_PASSWORD` `DB_SSLMODE` | PostgreSQL |
| `REDIS_HOST` `REDIS_PORT` | Redis |
| `MINIO_ENDPOINT` `MINIO_ACCESS_KEY` `MINIO_SECRET_KEY` `MINIO_BUCKET` `MINIO_USE_SSL` `MINIO_PUBLIC_URL` `MINIO_REGION` | Object storage (`MINIO_REGION` defaults to `us-east-1`; set it for S3 buckets in another region) |
| `JWT_SECRET` | Signs user session tokens (long random value) |
| `APP_TOKEN_SECRET` | HMAC shared with the web app — must match `kairso-web`'s `APP_SIGNATURE_SECRET` |
| `FIREBASE_CREDENTIALS_PATH` | Optional. Path to the Firebase service-account JSON: Google/Apple sign-in and push |
| `PUBLIC_URL` | URL of the web app, for the links in emails |
| `SMTP_HOST` `SMTP_PORT` `SMTP_USER` `SMTP_PASSWORD` `SMTP_FROM` | Optional. Sends password reset and email confirmation links (`SMTP_ALLOW_PLAIN=true` for a local test server without TLS) |
| `ADMIN_EMAILS` | Optional. Comma-separated emails made instance admins on sign-in (verified emails only); empty = the first account becomes admin; creating it with a password needs the setup code in the log |
| `KAIRSO_TELEMETRY` | Default `true`: one anonymous ping a day to `TELEMETRY_URL` (instance ID, version, platform, user/workspace ranges). `false` turns it off; dev builds never send |
| `TELEMETRY_COLLECTOR` | `true` only on the project's own server: receive pings at `/public/telemetry/*` and show the instance count (admin console → Instances) to `ADMIN_EMAILS` admins |

---

## Self-host

The server is not meant to run alone. Self-hosters run the all-in-one image [`alexcao194/kairso`](https://hub.docker.com/r/alexcao194/kairso) (web + API in one container) from Docker Hub — follow the guide there or at https://kairso.com/install.

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).
