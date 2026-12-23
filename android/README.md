# vitals for Android

A native Kotlin and Jetpack Compose app (`dev.dvjn.vitals`) that signs in to a vitals server, sends it the phone's Health Connect records, and links the server's connections.

## What it does

- **Sign in.** The person enters their server's address. The app reads the server's OAuth metadata (`/.well-known/oauth-authorization-server`), registers itself as a public client (RFC 7591) with the redirect URI `dev.dvjn.vitals:/oauth`, and signs in with the authorization code flow and PKCE (S256) in a Custom Tab, asking for `health:read health:write`. Tokens are kept in a file sealed with an AES-GCM key in the Android Keystore; one refresh runs at a time and the turned-over refresh token replaces the old one. Signing out revokes the refresh token at the server and forgets what was sent.
- **Health Connect sync.** The app asks to read the record types in `health/RecordTypes.kt` (heart rate, HRV, resting heart rate, steps, distance, floors, elevation, speed, power, active, total and basal calories, sleep with stages, exercise, oxygen saturation, respiratory rate, body and skin temperature, VO2 max, weight, height, body fat, lean, bone and water mass, blood pressure, blood glucose, hydration), plus history and background reads. A type's first sync takes a changes token, then streams its whole history newest first, a page at a time (50 records for types holding series of samples, such as heart rate, else 1,000), into batches of up to 2,000 records and 8 MiB, so only a page and a batch are held in memory. After each batch is sent it saves how far back it got, so a sync that stops resumes there, a day early. Later syncs read the type's changes from its token, upserts and deletions; a token is saved only after what it covers has been sent. Each record goes to `POST /api/health-connect/records` as its kind (the type's name in snake case), its `metadata.id`, its time or start time, and every field it holds with its metadata (origin package, device, last modified time). Health Connect's rate limit is waited out, up to about 15 minutes, and a failed request to the server is tried again up to three times. A run never crashes the app: a type that fails doesn't stop the others, and the Status screen shows the last error with its stack trace, to copy or share. While it runs, Status shows the type, how far back it has got and how many records it has sent.
- **When it syncs.** WorkManager runs the sync every 15 minutes, hour or six hours (Settings), while online and the battery isn't low; Sync Now runs it at once. Granting access runs it too.
- **Connections.** The app lists `GET /api/connections`; Connect opens the provider's `link_url` in a Custom Tab, which returns to `dev.dvjn.vitals:/connections`, and Sync Now calls `POST /api/connections/{provider}/sync`.

Screens: sign-in, Status (last sync, and per kind what was sent and what the server made of it), Health (Health Connect's availability and the app's access), Connections, and Settings (sync interval, sign out).

Debug builds add a Debug card to Settings that writes synthetic records to Health Connect as the app (a few days, or two years of dense watch-like history), and changes or deletes the latest steps record, for testing the sync on an emulator. They also send crash and diagnostic reports to the server's `POST /api/diagnostics`: a crash is written to a file and sent on the next launch, an error the sync caught is sent at once, each with the app, device and Health Connect versions, the stack trace, the latest steps the sync took and the app's Logcat tail. Release builds send none.

## Build

Needs a JDK 21 (the root `mise.toml` installs one) and the Android SDK with the platform the app compiles against (`compileSdk` in `app/build.gradle.kts`). Point Gradle at the SDK with `ANDROID_HOME` or `sdk.dir` in `android/local.properties`.

From the repository root:

- `mise run android:check`: lint, unit tests and the debug APK
- `mise run android:build`: the debug APK, at `android/app/build/outputs/apk/debug/app-debug.apk`
- `mise run android:install`: build and install on the connected device or emulator (`adb`)

## Install

Sideload the APK (`adb install -r app-debug.apk`, or open it on the phone). On Android 13 and older, install Health Connect from the Play Store first; Android 14 and newer have it built in. Then sign in, open Health, Allow Access (including past data and background access), and sync.

The fonts in `app/src/main/res/font` are Barlow and Barlow Condensed, under the SIL Open Font License.
