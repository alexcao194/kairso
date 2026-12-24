# kairso

**Kairso** is an open-source platform for teams: workspaces, projects, tasks, KPIs, attendance, workflows, meeting notes and quotes, with realtime updates and vi/en notifications.

This is the **all-in-one image**: the web app, the API and realtime WebSocket in one container behind a single port. It applies database migrations on start and generates its own secrets.

- **Multi-arch:** `linux/amd64`, `linux/arm64`
- **Tags:** `latest`, and one per release (e.g. `v0.2.0`)
- **Docs:** https://kairso.com/install

## Quick start

You need Docker with the Compose plugin.

1. Create a folder (e.g. `kairso/`) with two files:

**`docker-compose.yml`**
```yaml
# Kairso self-host: the all-in-one Kairso image plus PostgreSQL, Redis and MinIO.
# Put this file next to .env, then: docker compose up -d
# Using your own PostgreSQL / S3 / Redis? Delete those services (and depends_on) and
# set DB_* / MINIO_* / REDIS_* in .env.
name: kairso

services:
  kairso:
    image: alexcao194/kairso:${KAIRSO_TAG:-latest}
    restart: unless-stopped
    ports:
      - "${PUBLIC_PORT:-8080}:80"
    env_file: .env
    volumes:
      - kairso-data:/data
      # Google/Apple sign-in and push notifications (optional): see Firebase in .env, then uncomment.
      # - ./firebase-credentials.json:/etc/kairso/firebase-credentials.json:ro
    depends_on:
      postgres: { condition: service_healthy }
      redis: { condition: service_healthy }
      minio: { condition: service_started }

  postgres:
    image: postgres:15-alpine
    restart: unless-stopped
    environment:
      POSTGRES_USER: kairso
      POSTGRES_PASSWORD: ${DB_PASSWORD}
      POSTGRES_DB: kairso
    volumes:
      - postgres-data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U kairso"]
      interval: 5s
      timeout: 5s
      retries: 10

  redis:
    image: redis:alpine
    restart: unless-stopped
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 10s
      timeout: 5s
      retries: 5

  minio:
    image: bitnamilegacy/minio:latest
    restart: unless-stopped
    environment:
      MINIO_ROOT_USER: ${MINIO_ACCESS_KEY}
      MINIO_ROOT_PASSWORD: ${MINIO_SECRET_KEY}
      MINIO_DEFAULT_BUCKETS: kairso:download
      MINIO_API_CORS_ALLOW_ORIGIN: "*"
    volumes:
      - minio-data:/bitnami/minio/data

volumes:
  kairso-data:
  postgres-data:
  minio-data:
```

**`.env`** — fill in the passwords
```env
# Kairso self-host settings. Fill in the passwords.
PUBLIC_URL=http://localhost:8080
PUBLIC_PORT=8080

DB_PASSWORD=change-me
MINIO_ACCESS_KEY=kairso
MINIO_SECRET_KEY=change-me-please

# Email (optional): lets people reset a forgotten password and confirm their address. Without
# it, admins create set-password links in the console.
# SMTP_HOST=smtp.example.com
# SMTP_PORT=587
# SMTP_USER=
# SMTP_PASSWORD=
# SMTP_FROM=Kairso <kairso@example.com>

# Firebase (optional): Google/Apple sign-in and push notifications. Fill in the web config
# (Project settings > Your apps > SDK config), save the service account key as
# firebase-credentials.json and uncomment its line in docker-compose.yml.
# FIREBASE_API_KEY=
# FIREBASE_AUTH_DOMAIN=
# FIREBASE_PROJECT_ID=
# FIREBASE_STORAGE_BUCKET=
# FIREBASE_MESSAGING_SENDER_ID=
# FIREBASE_APP_ID=
# FIREBASE_VAPID_KEY=

# Optional
# KAIRSO_TAG=v0.2.0
# MAX_UPLOAD_SIZE=200m
```

2. Start it:
```bash
docker compose up -d
```

Open `http://localhost:8080` (or your `PUBLIC_URL`) and create the first account; it becomes the admin. Sign-up asks for a one-time setup code, printed in the log:

```bash
docker compose logs kairso | grep setup_code
```

The admin console (account menu) adds more people, creates set-password links and controls who may sign up.

## Google/Apple sign-in and push (optional)

Email and password work out of the box. To add Google and Apple sign-in and push notifications, connect your own Firebase project:

1. Enable the providers under **Authentication → Sign-in method** and add your domain under **Authentication → Settings → Authorized domains**.
2. Fill in `FIREBASE_*` in `.env` (Project settings → Your apps → SDK config).
3. Save a service account key (Project settings → Service accounts → Generate new private key) as `firebase-credentials.json`, and uncomment its line in `docker-compose.yml`.

**Upgrading an install that already uses Firebase?** Keep that line in your `docker-compose.yml`. People who signed in with a Firebase email and password are asked to choose a new password the next time they sign in; Google and Apple accounts carry on as before.

Upgrade with `docker compose pull && docker compose up -d`. Data lives in Docker volumes and survives upgrades.

## Bring your own PostgreSQL / S3 / Redis

Delete the `postgres`, `redis` and/or `minio` services (and their `depends_on` entries), then point Kairso at yours in `.env`:

```env
DB_HOST=your-db-host        # PostgreSQL 15+
DB_USER=kairso
DB_NAME=kairso
DB_SSLMODE=require
MINIO_ENDPOINT=s3.amazonaws.com   # any S3-compatible storage, host[:port]
MINIO_USE_SSL=true
MINIO_BUCKET=your-bucket
MINIO_PUBLIC_URL=https://your-bucket.s3.amazonaws.com
REDIS_HOST=your-redis
```

## Environment variables

| Variable | Default | Purpose |
|---|---|---|
| `PUBLIC_URL` | `http://localhost:8080` | URL users open |
| `DB_HOST` `DB_PORT` `DB_USER` `DB_PASSWORD` `DB_NAME` `DB_SSLMODE` | `postgres` `5432` `kairso` — `kairso` `disable` | PostgreSQL 15+ (`DB_PASSWORD` required) |
| `REDIS_HOST` `REDIS_PORT` | `redis` `6379` | Redis |
| `MINIO_ENDPOINT` `MINIO_ACCESS_KEY` `MINIO_SECRET_KEY` `MINIO_BUCKET` `MINIO_USE_SSL` | `minio:9000` — — `kairso` `false` | S3-compatible storage (keys required) |
| `MINIO_PUBLIC_URL` | `<PUBLIC_URL>/cdn` | Public URL of the bucket; unset = served through the container |
| `MINIO_REGION` | `us-east-1` | Region of the bucket; set it when using S3 in another region |
| `FIREBASE_API_KEY` `FIREBASE_AUTH_DOMAIN` `FIREBASE_PROJECT_ID` `FIREBASE_STORAGE_BUCKET` `FIREBASE_MESSAGING_SENDER_ID` `FIREBASE_APP_ID` `FIREBASE_VAPID_KEY` | — | Optional. Firebase web config, for Google/Apple sign-in and push |
| `FIREBASE_CREDENTIALS_JSON` / `FIREBASE_CREDENTIALS_PATH` | `/etc/kairso/firebase-credentials.json` | Optional. Firebase service account (content or path) |
| `SMTP_HOST` `SMTP_PORT` `SMTP_USER` `SMTP_PASSWORD` `SMTP_FROM` | — `587` — — — | Optional. Sends password reset and email confirmation links |
| `JWT_SECRET` `APP_TOKEN_SECRET` | generated into `/data/secrets.env` | Session and internal signing secrets |
| `FIREBASE_MEASUREMENT_ID` | — | GA4 measurement ID for web analytics; empty = no analytics |
| `ADMIN_EMAILS` | — | Comma-separated emails that become instance admins on sign-in (verified emails only). Empty = the first account becomes admin |
| `KAIRSO_TELEMETRY` | `true` | One anonymous ping a day (random instance ID, version, platform, rough user/workspace ranges; nothing else) so the project can count running servers. `false` = off |
| `MAX_UPLOAD_SIZE` | `200m` | Upload size limit |
| `PDF_FONT_DIR` | `/data/fonts` | Folder with the Times New Roman `.ttf` files for PDF export (see below) |

Behind HTTPS: put Caddy, Traefik or nginx in front of `PUBLIC_PORT` and set `PUBLIC_URL=https://your-domain`.

## PDF font (Times New Roman)

Quotes and meeting minutes are exported to PDF in **Times New Roman**. Its licence does not allow
shipping it in this image, so the image uses **Liberation Serif** (same letter widths, full
Vietnamese) until you add the real font:

1. Copy the four Times New Roman files from a licensed Windows or macOS machine
   (`C:\Windows\Fonts\times.ttf`, `timesbd.ttf`, `timesi.ttf`, `timesbi.ttf`, or on macOS
   `/System/Library/Fonts/Supplemental/Times New Roman*.ttf`) into a `fonts` folder next to
   `docker-compose.yml`.
2. Mount it into the container and restart:

   ```yaml
   services:
     kairso:
       volumes:
         - kairso-data:/data
         - ./fonts:/data/fonts:ro
   ```

   ```bash
   docker compose up -d
   ```

The log line `PDF font font="Times New Roman"` confirms it was picked up; `Times New Roman not
found` means Liberation Serif is in use. Another folder works too: set `PDF_FONT_DIR`.

## Source code

Kairso is open source: https://github.com/alexcao194/kairso
