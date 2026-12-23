# vitals for Android

A native Kotlin and Jetpack Compose app (`dev.dvjn.vitals`) that signs in to a vitals server, sends it the phone's Health Connect records, and links the server's connections.

## What it does

- **Sign in.** The person enters their server's address. The app reads the server's OAuth metadata (`/.well-known/oauth-authorization-server`), registers itself as a public client (RFC 7591) with the redirect URI `dev.dvjn.vitals:/oauth`, and signs in with the authorization code flow and PKCE (S256) in a Custom Tab, asking for `health:read health:write`. Tokens are kept in a file sealed with an AES-GCM key in the Android Keystore; one refresh runs at a time and the turned-over refresh token replaces the old one. Signing out revokes the refresh token at the server and forgets what was sent.
- **Health Connect sync.** The app asks to read the record types in `health/RecordTypes.kt` (heart rate, HRV, resting heart rate, steps, distance, floors, elevation, speed, power, active, total and basal calories, sleep with stages, exercise, oxygen saturation, respiratory rate, body and skin temperature, VO2 max, weight, height, body fat, lean, bone and water mass, blood pressure, blood glucose, hydration), plus history and background reads. A type with history to send first takes a changes token and finds its oldest record. History then goes a week at a time, Monday to Sunday, newest first: within a week every such type is read, a page at a time (50 records for types holding series of samples, such as heart rate, else 1,000), into batches of up to 2,000 records and 8 MiB, so only a page and a batch are held in memory, and the week before follows once every type has sent the week. After each batch is sent the type saves how far back it got, so a sync that stops resumes in the week it stopped in, a day before where it got to. A type with no records is finished at once, and one whose week reaches its oldest record is finished then: its history is exhausted, it is read no further back, and its token is kept. Later syncs read a finished type's changes from its token, upserts and deletions; a token is saved only after what it covers has been sent, and one Health Connect no longer has sends history again from a day before the last sync. Each record goes to `POST /api/health-connect/records` as its kind (the type's name in snake case), its `metadata.id`, its time or start time, and every field it holds with its metadata (origin package, device, last modified time). Health Connect's rate limit is waited out, up to about 15 minutes, and a failed request to the server is tried again up to three times. A run never crashes the app: a type that fails doesn't stop the others, and the main screen shows the last error, with its stack trace a step behind it, to copy or share. While it runs, the status card shows the week being sent, the types done in it and how many records have gone.
- **When it syncs.** Every sync is WorkManager work. One runs every 15 minutes, hour or six hours (Settings), while online and the battery isn't low; Sync Now runs one at once, and so does granting access. A sync the person asked for, or one with history still to send, runs as a `dataSync` foreground service with a notification of its progress (the week, the type, records sent), so it carries on with the screen off or the app closed. If the process dies, WorkManager starts the sync again and it resumes where it got to; a run that fails for a passing reason is tried again, backing off from 30 seconds. Where Android won't start a foreground service (from the background on Android 12 and newer, or once Android 15's six hours a day of `dataSync` are spent), the sync goes on as ordinary background work, about ten minutes at a time. The app asks once to show notifications (Android 13 and newer), before it first asks for access; the sync runs either way.
- **Connections.** The app lists `GET /api/connections`; Connect opens the provider's `link_url` in a Custom Tab, which returns to `dev.dvjn.vitals:/connections`, and Sync Now calls `POST /api/connections/{provider}/sync`.

## Screens

The app is a companion to the server: it shows whether the phone's records are getting there, and what to do when they aren't. It has one main screen and no tabs.

- **Sign in**: the server's address and Sign in.
- **Main screen.** A status card says where the sync stands and holds the one thing to do about it: Allow access before anything may be read; the week being sent and a progress bar while history goes, or the type whose changes are read; the last sync and Sync now once it's through; the error, Sync now and Details or Review access when the last run failed. Under it, Sources: Health Connect (this phone) and each of the server's connections, with its state and its action. Then Sent per kind: what each kind has sent and what the server made of it.
- **Health Connect** (from its source row): what's allowed, type by type, with Allow access and a way into Health Connect's own settings.
- **Last error** (from Details): the message and stack trace, to copy or share.
- **Settings** (the gear in the top bar): the sync interval, the server and Sign out.

The screens are Material 3 components at their own sizes: a large top app bar that collapses on scroll, cards, list items, buttons, a segmented button, a progress bar, a dialog and snackbars. The three screens behind the main one open and close along Material's shared axis, and the back gesture drives the way back as it's made. Screens draw edge to edge and follow the system's light or dark theme and font size.

What makes it the web app's sibling is the theme: volt as the primary colour with near-black on it, filling the status card; the web's neutrals as surfaces, near-black in the dark; Barlow Condensed bold italic for display, headline and large title text and Barlow for the rest; the triangle beside the title; and the lean of the web's buttons as the shape of each screen's main button.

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
