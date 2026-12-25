# Kairso — iOS

Native iOS app for Kairso, written in SwiftUI (iOS 15+).

Get it on the [App Store](https://apps.apple.com/us/app/kairso/id6785464828), or join the beta on [TestFlight](https://testflight.apple.com/join/vD9txZNd).

## Requirements

- Xcode 16 or later. Swift packages (Firebase 12.x, GoogleSignIn 9.x) resolve on first build.

## Build

Open `Kairso.xcodeproj`, choose your team under *Signing & Capabilities*, and run. From
the command line:

```bash
xcodebuild -project Kairso.xcodeproj -scheme Kairso -destination 'generic/platform=iOS Simulator' build
```

The project uses a synchronized folder: any file added under `Kairso/` joins the target.

## How it talks to the server

Same as Android: requests go to `<server>/api/proxy/v1/...` with a bearer JWT or a
personal API key, so the HMAC secret never ships in the app. Realtime uses `wss://<server>/ws`.

## Sign-in

Email and password go straight to the Kairso API (`/v1/auth/login`). The app asks the server what it
offers (`/v1/auth/methods`) and shows Apple and Google only when that server has Firebase. An account
that still has a Firebase email password is asked to choose a new Kairso password before it gets in.

## Firebase and capabilities

- `Kairso/GoogleService-Info.plist` (not committed) enables the Firebase SDK, push (FCM via
  APNs) and Google sign-in. Set `GOOGLE_REVERSED_CLIENT_ID` in the target's build settings
  to the plist's `REVERSED_CLIENT_ID` (it is the URL scheme Google sign-in returns to).
- Without the plist, Apple and Google sign-in (and the one-time check of an old Firebase
  password) fall back to the Firebase Auth REST API using `KAIRSO_FIREBASE_API_KEY`; push stays off.
- Entitlements (`Kairso.entitlements`): Push Notifications, Sign in with Apple, Access Wi-Fi
  Information (attendance checks the office Wi-Fi BSSID). Enable the same capabilities on the
  App ID, and upload an APNs key to the Firebase project for push.

## Update notice

`Core/AppUpdate.swift` asks the App Store for the published version at most every six hours. When it
is newer, a yellow dot shows on the workspace avatar and the menu links to the App Store page.

## Code layout

| Path | What it is |
|---|---|
| `API/Generated/` | **Generated** models + `KairsoAPI`. Do not edit; run `make mobile-api` from the repo root. |
| `API/APIClient.swift` | HTTP, token refresh, explicit-null PATCH, presigned uploads |
| `Core/` | Session (Keychain), auth (Kairso password; Firebase SDK / REST for Apple and Google), realtime, location, domain helpers |
| `UI/` | Theme tokens, components, `Query`/`Paged` loaders, shell (tabs, routes, workspace menu) |
| `Features/` | Screens, matching the Android app |
| `Resources/Localizable.xcstrings`, `InfoPlist.xcstrings` | **Generated** from `scripts/mobile-strings.json` (`make mobile-strings`) |
