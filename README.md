# Kairso

**Kairso** is an open-source platform for teams to manage workspaces, projects, tasks, KPIs, attendance, workflows, meeting notes and quotes, with realtime updates and an interface in 12 languages.

- 💻 Source: **https://github.com/alexcao194/kairso**
- 🌐 Website & docs: **https://kairso.com** ([Install & self-host guide](https://kairso.com/install))
- 🚀 Hosted app: **https://app.kairso.com**
- 📱 iOS: **[App Store](https://apps.apple.com/us/app/kairso/id6785464828)** · beta on **[TestFlight](https://testflight.apple.com/join/vD9txZNd)**
- 🤖 Android: APK on **[GitHub Releases](https://github.com/alexcao194/kairso/releases)**
- 🐳 Image: **[`alexcao194/kairso`](https://hub.docker.com/r/alexcao194/kairso)** — all-in-one (web + API), multi-arch `amd64` + `arm64`

## Architecture

![Kairso architecture](docs/architecture.png)

<sub>Source: [`docs/architecture.svg`](docs/architecture.svg). After editing it, re-render the PNG with headless Chrome:
`chrome --headless --force-device-scale-factor=2 --window-size=1360,660 --screenshot="$PWD/docs/architecture.png" "file://$PWD/docs/architecture.svg"`</sub>

- **One entry point.** nginx sends WebSocket traffic (`/ws`) straight to the API and everything else to Next.js. The browser never calls the API directly: Next.js forwards `/api/proxy/*` to the API and signs each request with an HMAC `X-App-Token`.
- **Auth.** Users sign in with an email and password kept by Kairso (argon2id), or with Google or Apple when the server has a Firebase project; either way the API issues its own JWT. AI assistants use a personal API key (`ksk_…`) or an OAuth token, and every MCP tool runs through the same REST handlers, so they get exactly the user's permissions.
- **Realtime.** Every change is published as an event to both the hub, which pushes it to open WebSockets (the web refreshes the matching React Query cache), and the webhook dispatcher. With a Firebase project, notifications are also sent to phones and browsers through Firebase Cloud Messaging.
- **Files.** The API hands out presigned URLs; files go between the browser and MinIO/S3 without passing through the API.
- **Redis** is part of the stack and its settings are required, but no code uses it yet.

## Repository layout

| Path | What it is |
|---|---|
| [`server/`](server) | Go API server: REST API, realtime WebSocket hub, migrations ([README](server/README.md)) |
| [`web/`](web) | Next.js web app, with a signing proxy to the API ([README](web/README.md)) |
| [`android/`](android) | Android app, Kotlin + Jetpack Compose ([README](android/README.md)) |
| [`ios/`](ios) | iOS app, SwiftUI ([README](ios/README.md)) |
| [`scripts/`](scripts) | Generators for the mobile API layer, UI strings and Android icons (`make mobile-api`, `make mobile-strings`, `make mobile-icons`) |
| [`deploy/selfhost/`](deploy/selfhost) | The `docker-compose.yml` and `.env.example` self-hosters copy |
| [`deploy/image/`](deploy/image) | Entrypoint and nginx config of the all-in-one image (built from the root `Dockerfile`) |
| [`deploy/dockerhub/`](deploy/dockerhub) | Docker Hub overview page |

Both apps are versioned together: a `v*` tag builds and deploys both, and publishes one image, `kairso`, with that version.

## Languages

Vietnamese, English, Chinese (Simplified), Spanish, French, German, Portuguese (Brazil), Russian, Japanese, Korean, Indonesian and Hindi. Exported Excel and PDF files, their names, e-mails, notifications and API errors follow the reader's language.

| Where | Texts | Adding one |
|---|---|---|
| Web | `web/lib/i18n/messages/<module>.ts` (vi, en), `web/lib/i18n/locales/<lang>/<module>.ts` (the rest) | TypeScript reports every language that misses a key |
| Mobile | `scripts/mobile-strings.json` (en, vi), `scripts/mobile-strings/<lang>.json` (the rest) | `make mobile-strings` lists what is missing, then writes the Android and iOS resources |
| Server | The Vietnamese text in the code is the key: `i18n.T(locale, "…")`; errors are translated on the way out. Translations: `server/internal/i18n/locales/<lang>.json` | `go test ./internal/i18n` lists what is missing |

Two limits: Decree 30 documents are always in Vietnamese, and Hindi PDFs have English labels (the PDF library cannot shape Devanagari).

## Self-host

Self-hosting uses the prebuilt image from Docker Hub; no need to clone this repo. Follow the guide on [Docker Hub](https://hub.docker.com/r/alexcao194/kairso) or at https://kairso.com/install: one `docker-compose.yml`, one `.env`, then `docker compose up -d`. No outside account is needed: people sign in with an email and password. Google/Apple sign-in and push (Firebase) and emails (SMTP) are optional.

Set `ADMIN_EMAILS` in `.env` to choose the instance admins: comma-separated emails that become admins when they sign in with a verified email. Left empty, the first account becomes the admin (sign-up asks for the setup code printed in the server log). Admins run the instance from the console in the account menu (create, edit and delete users and workspaces, set-password links, sign-up policy, system status, audit log).

Each server sends one anonymous ping a day (a random instance ID, the version, the platform and rough user/workspace ranges; no names, emails or content) so we know how many servers run Kairso. Set `KAIRSO_TELEMETRY=false` to turn it off.

This repository is for developing Kairso.

## Develop from source

Requires Go 1.25+, Node.js 20+ and Docker. A Firebase project is optional (Google/Apple sign-in and push).

```bash
make server-dev      # backend stack in Docker (PostgreSQL, Redis, MinIO, API with hot reload)
make web-install     # npm install in web/
make web-dev         # Next.js dev server on :3000
make api             # after changing API handlers: regenerate Swagger, then the web API client
```

See each app's README for environment variables and details.

## Contributing

Bug reports and feature ideas go to [GitHub Issues](https://github.com/alexcao194/kairso/issues); pull requests are welcome. See [server/CONTRIBUTING.md](server/CONTRIBUTING.md) for conventions.
