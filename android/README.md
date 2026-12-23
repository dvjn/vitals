# vitals for Android

A native Kotlin and Jetpack Compose app (`dev.dvjn.vitals`) that signs in to a vitals server, sends it the phone's Health Connect records, and links the server's connections.

## What it does

- **Sign in.** The person enters their server's address. The app reads the server's OAuth metadata (`/.well-known/oauth-authorization-server`), registers itself as a public client (RFC 7591) with the redirect URI `dev.dvjn.vitals:/oauth`, and signs in with the authorization code flow and PKCE (S256) in a Custom Tab, asking for `health:read health:write`. Tokens are kept in a file sealed with an AES-GCM key in the Android Keystore; one refresh runs at a time and the turned-over refresh token replaces the old one. Signing out revokes the refresh token at the server and forgets what was sent.
- **Health Connect sync.** The app asks to read the record types in `health/RecordTypes.kt` (heart rate, HRV, resting heart rate, steps, distance, floors, elevation, speed, power, active, total and basal calories, sleep with stages, exercise, oxygen saturation, respiratory rate, body and skin temperature, VO2 max, weight, height, body fat, lean, bone and water mass, blood pressure, blood glucose, hydration), plus history and background reads. A type's first sync takes a changes token, then streams its whole history newest first, a page at a time (50 records for types holding series of samples, such as heart rate, else 1,000), into batches of up to 2,000 records and 8 MiB, so only a page and a batch are held in memory. After each batch is sent it saves how far back it got, so a sync that stops resumes there, a day early. Later syncs read the type's changes from its token, upserts and deletions; a token is saved only after what it covers has been sent. Each record goes to `POST /api/health-connect/records` as its kind (the type's name in snake case), its `metadata.id`, its time or start time, and every field it holds with its metadata (origin package, device, last modified time). Health Connect's rate limit is waited out, up to about 15 minutes, and a failed request to the server is tried again up to three times. A run never crashes the app: a type that fails doesn't stop the others, and the main screen shows the last error, with its stack trace a step behind it, to copy or share. While it runs, the main screen shows the type, how far back it has got, how many records it has sent and a tick per record type.
- **When it syncs.** Every sync is WorkManager work. One runs every 15 minutes, hour or six hours (Settings), while online and the battery isn't low; Sync Now runs one at once, and so does granting access. A sync the person asked for, or one with history still to send, runs as a `dataSync` foreground service with a notification of its progress (the type, how far back, records sent), so it carries on with the screen off or the app closed. If the process dies, WorkManager starts the sync again and it resumes where it got to; a run that fails for a passing reason is tried again, backing off from 30 seconds. Where Android won't start a foreground service (from the background on Android 12 and newer, or once Android 15's six hours a day of `dataSync` are spent), the sync goes on as ordinary background work, about ten minutes at a time. The app asks once to show notifications (Android 13 and newer); the sync runs either way.
- **Connections.** The app lists `GET /api/connections`; Connect opens the provider's `link_url` in a Custom Tab, which returns to `dev.dvjn.vitals:/connections`, and Sync Now calls `POST /api/connections/{provider}/sync`.

## Screens

The app is a companion to the server: it shows whether the phone's records are getting there, and what to do when they aren't. It has one main screen and no tabs.

- **Sign in**: the server's address and Sign In.
- **Main screen.** A lead card says where the sync stands and holds the one thing to do about it: Allow Access before anything may be read; the type, date reached and progress while a sync runs; the last sync and Sync Now once it's through; the error, Sync Now and Details or Review Access when the last run failed. Under it, Sources: Health Connect (this phone) and each of the server's connections, with its state and its action. Then what each kind has sent and what the server made of it.
- **Health Connect** (from its source row): what's allowed, type by type, with Allow Access and a way into Health Connect's own settings.
- **Last error** (from Details): the message and stack trace, to copy or share.
- **Settings** (from the top bar): the sync interval, the server and Sign Out.

The three screens behind the main one close with the back arrow or the system back gesture, with Android's predictive back. Screens draw edge to edge, follow the system's light or dark theme and font size, and use the web app's look: Barlow and Barlow Condensed, volt on near-black or off-white, slanted primary buttons and segments, tight corners.

Debug builds add a Debug card to Settings that writes synthetic records to Health Connect as the app (a few days, or two years of dense watch-like history), and changes or deletes the latest steps record, for testing the sync on an emulator. They also send crash and diagnostic reports to the server's `POST /api/diagnostics`: a crash is written to a file and sent on the next launch, an error the sync caught is sent at once, and a sync that stopped without an error is sent as a `log` (the system stopped its work, with the stop reason; or its process died, with Android's exit reason, sent on the next launch), each with the app, device and Health Connect versions, the stack trace, the latest steps the sync took and the app's Logcat tail. Release builds send none.

## Build

Needs a JDK 21 (the root `mise.toml` installs one) and the Android SDK with the platform the app compiles against (`compileSdk` in `app/build.gradle.kts`). Point Gradle at the SDK with `ANDROID_HOME` or `sdk.dir` in `android/local.properties`.

From the repository root:

- `mise run android:check`: lint, unit tests and the debug APK
- `mise run android:build`: the debug APK, at `android/app/build/outputs/apk/debug/app-debug.apk`
- `mise run android:install`: build and install on the connected device or emulator (`adb`)

## Install

Sideload the APK (`adb install -r app-debug.apk`, or open it on the phone). On Android 13 and older, install Health Connect from the Play Store first; Android 14 and newer have it built in. Then sign in and Allow Access (including past data and background access); the first sync starts by itself.

The fonts in `app/src/main/res/font` are Barlow and Barlow Condensed, under the SIL Open Font License.
