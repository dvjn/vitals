# vitals for Android

A native Kotlin and Jetpack Compose app (`dev.dvjn.vitals`) that signs in to a vitals server, sends it the phone's Health Connect records, and links the server's connections.

## What it does

- **Sign in.** The person enters their server's address. The app reads the server's OAuth metadata (`/.well-known/oauth-authorization-server`), registers itself as a public client (RFC 7591) with the redirect URI `dev.dvjn.vitals:/oauth`, and signs in with the authorization code flow and PKCE (S256) in a Custom Tab, asking for `health:read health:write`. Tokens are kept in a file sealed with an AES-GCM key in the Android Keystore; one refresh runs at a time and the turned-over refresh token replaces the old one. Signing out revokes the refresh token at the server and forgets what was sent.
- **Health Connect sync.** The app asks to read the record types in `health/RecordTypes.kt` (heart rate, HRV, resting heart rate, steps, distance, floors, elevation, speed, power, active, total and basal calories, sleep with stages, exercise, oxygen saturation, respiratory rate, body and skin temperature, VO2 max, weight, height, body fat, lean, bone and water mass, blood pressure, blood glucose, hydration), plus history and background reads. A type's first sync takes a changes token, then reads its whole history in 30-day windows, newest first, overlapping by a day; later syncs read the type's changes from its token, upserts and deletions. A token is saved only after what it covers has been sent, so a sync that stops is picked up by the next. Each record goes to `POST /api/health-connect/records` as its kind (the type's name in snake case), its `metadata.id`, its time or start time, and every field it holds with its metadata (origin package, device, last modified time), in batches of up to 1,000 records and 8 MiB.
- **When it syncs.** WorkManager runs the sync every 15 minutes, hour or six hours (Settings), while online and the battery isn't low; Sync Now runs it at once. Granting access runs it too.
- **Connections.** The app lists `GET /api/connections`; Connect opens the provider's `link_url` in a Custom Tab, which returns to `dev.dvjn.vitals:/connections`, and Sync Now calls `POST /api/connections/{provider}/sync`.

Screens: sign-in, Status (last sync, and per kind what was sent and what the server made of it), Health (Health Connect's availability and the app's access), Connections, and Settings (sync interval, sign out).

Debug builds add a Debug card to Settings that writes synthetic records to Health Connect as the app, and changes or deletes the latest steps record, for testing the sync on an emulator.

## Build

Needs a JDK 21 (the root `mise.toml` installs one) and the Android SDK with the platform the app compiles against (`compileSdk` in `app/build.gradle.kts`). Point Gradle at the SDK with `ANDROID_HOME` or `sdk.dir` in `android/local.properties`.

From the repository root:

- `mise run android:check`: lint, unit tests and the debug APK
- `mise run android:build`: the debug APK, at `android/app/build/outputs/apk/debug/app-debug.apk`
- `mise run android:install`: build and install on the connected device or emulator (`adb`)

## Install

Sideload the APK (`adb install -r app-debug.apk`, or open it on the phone). On Android 13 and older, install Health Connect from the Play Store first; Android 14 and newer have it built in. Then sign in, open Health, Allow Access (including past data and background access), and sync.

The fonts in `app/src/main/res/font` are Barlow and Barlow Condensed, under the SIL Open Font License.
