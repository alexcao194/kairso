# Kairso — Android

Native Android app for Kairso, written in Kotlin with Jetpack Compose (Material 3).

## Requirements

- JDK 17+ (the build runs on 21), Android SDK with platform 37
- Gradle comes from the wrapper (`./gradlew`)

## Build

```bash
./gradlew :app:assembleDebug        # app/build/outputs/apk/debug/app-debug.apk
./gradlew :app:assembleRelease      # signed with keystore.properties, minified with R8
./gradlew :app:installDebug         # install on a connected device / emulator
```

## How it talks to the server

The app never holds the HMAC app secret. Every call goes through the web app's signing
proxy, `<server>/api/proxy/v1/...`, with `Authorization: Bearer <JWT>` (or a personal
API key `ksk_…`). The server address
defaults to `https://app.kairso.com` and can be changed on the sign-in screen (self-hosting).

Realtime updates use the same WebSocket as the web (`wss://<server>/ws?token=…`); each
event refreshes the screens that depend on it (`data/realtime/Realtime.kt`).

## Sign-in

Email and password go straight to the Kairso API (`/v1/auth/login`). The app asks the server what it
offers (`/v1/auth/methods`) and shows Google and Apple only when that server has Firebase. An account
that still has a Firebase email password is asked to choose a new Kairso password before it gets in.

## Firebase

- `app/google-services.json` (not committed) enables the Firebase SDK: push notifications
  (FCM), Sign in with Apple, and Google sign-in through the SDK.
- Without it the app still builds. Google sign-in (and the one-time check of an old
  Firebase password) then goes through the Firebase Auth REST API with the project's public web API key (`kairso.firebaseApiKey`
  Gradle property). Push stays off.
- Google sign-in uses Credential Manager with the Firebase project's **web** OAuth client ID
  (`kairso.googleWebClientId` Gradle property). The SHA-1 of every signing key that ships
  (debug, release, Play App Signing) must be added to the Android app in the Firebase console.

## In-app updates

Release builds look at GitHub Releases at most every six hours (`data/update/AppUpdater.kt`). When an
asset named `kairso-<versionName>-<versionCode>.apk` has a higher version code, a yellow dot shows on
the workspace avatar, and the menu offers the update: the app downloads the APK, checks its SHA-256
and opens Android's installer. Keep that file name when publishing. Debug builds and copies installed
from Google Play don't check. Google Play restricts `REQUEST_INSTALL_PACKAGES`: drop the permission
from a build meant for Play.

## Release signing

`keystore.properties` (not committed) points at the upload key:

```
storeFile=kairso-release.jks
storePassword=…
keyAlias=kairso
keyPassword=…
```

Back up `kairso-release.jks` and its password: a lost key means a new app listing.
Print the fingerprints with:

```bash
keytool -list -v -keystore kairso-release.jks -alias kairso
```

## Code layout

| Path | What it is |
|---|---|
| `data/api/generated/` | **Generated** models + `KairsoApi` (one suspend function per endpoint). Do not edit; run `make mobile-api` from the repo root. |
| `data/api/ApiClient.kt` | HTTP, token refresh, explicit-null PATCH (`sendRaw`), presigned uploads |
| `data/session`, `data/auth`, `data/push`, `data/realtime` | Session (DataStore), sign-in, FCM, WebSocket |
| `domain/Domain.kt` | Priority mapping (API 4 = P0), statuses, dates, money — mirrors `web/lib/domain` |
| `ui/theme`, `ui/components` | Tokens from `web/app/globals.css`, shared components, `rememberQuery` |
| `ui/shell/MainShell.kt` | Five tabs (UI spec §4 mobile), navigation routes, workspace menu |
| `feature/*` | Screens: home, inbox, tasks, threads, calendar & attendance, projects, files, quotes, meetings, performance, analytics, settings |

UI strings are generated from `scripts/mobile-strings.json` (`make mobile-strings`) into
`res/values` (English) and `res/values-<lang>` (the other 11 languages).
