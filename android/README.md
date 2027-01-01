# vitals for Android

A Kotlin and Jetpack Compose app (`dev.dvjn.vitals`) that signs in to a vitals server, sends it the phone's Health Connect records, and links the server's connections. It needs Android 14 or newer.

## How it works

- **Sign in.** OAuth against the server's address: discovery, dynamic registration with the redirect URI `dev.dvjn.vitals:/oauth`, then the authorization code flow with PKCE in a Custom Tab, for `health:read health:write`. The tokens are kept in a file sealed with an Android Keystore key. One refresh runs at a time, and once begun it finishes and is saved even if the sync is stopped, as the server revokes the tokens when a replaced refresh token is used after its successor.
- **History.** The first sync sends every record of the types in `health/RecordTypes.kt`, a week at a time, newest first, all types within a week. Records are read in pages and sent in batches capped by count and bytes, so only a page and a batch are in memory. Each type saves how far back it got after every batch, and a sync that stops resumes there.
- **Changes.** A type whose history is sent reads its upserts and deletions from a Health Connect changes token, taken before its history began and saved only after what it covers has been sent. When a token expires, history is sent again from a day before the last sync.
- **When it syncs.** Under WorkManager: every 15 minutes, hour or six hours, on Sync now, and when access is granted. A sync the person asked for, or one with history to send, runs as a `dataSync` foreground service with a progress notification where Android allows it. A phone that restricts the app's battery use stops syncs in the background; setting it to Unrestricted lets them finish.
- **Failures.** Health Connect's rate limit is waited out, and failed requests are retried. A type that fails doesn't stop the others. Home says the sync failed, and Last error shows the stack trace to share.
- **Connections.** Connect opens the provider's `link_url` in a Custom Tab, which returns to `dev.dvjn.vitals:/connections`.

Debug builds also send crashes, caught errors and interrupted syncs to the server's `POST /api/diagnostics`, with the device, the latest sync steps and the app's Logcat tail. Release builds send none.

The pages are stock Material 3 components with the web app's colours, fonts and square corners, set in `ui/theme`. Each is its own activity, so Android draws the transitions and the back gesture. The fonts, Barlow and Barlow Condensed, are under the SIL Open Font License, which the app carries in `assets/licenses`.

## Build

Needs a JDK 21 (the root `mise.toml` installs one) and the Android SDK, at `ANDROID_HOME` or `sdk.dir` in `android/local.properties`. From the repository root:

- `mise run android:check`: lint, unit tests, and the debug and release APKs
- `mise run android:build`: the debug APK, at `android/app/build/outputs/apk/debug/app-debug.apk`
- `mise run android:install`: build and install on the connected device or emulator (`adb`)
- `mise run android:release`: the release APK, in `android/app/build/outputs/apk/release`, signed with the key in `ANDROID_KEYSTORE_FILE` (its path), `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` and `ANDROID_KEY_PASSWORD`, or unsigned without them

## Install

Open a release's `vitals-<version>.apk` on the phone, or `adb install -r` it. A debug build is signed with another key, so one can't replace the other: uninstall it first. Sign in, tap Health Connect and allow access, including past data and background access; the first sync starts by itself.
