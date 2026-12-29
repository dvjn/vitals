# vitals

A personal health warehouse: one store for activity, heart rate, sleep and other health data from several sources, keeping every revision of each record as its source sent it.

## Layout

- `server/`: the warehouse, a Laravel Go app on PostgreSQL with an Inertia and React frontend.
- `deploy/`: a Compose file and settings to run the server with.
- `android/`: the Android app, which sends the phone's Health Connect records to the server and links its connections. Building and installing it: `android/README.md`.

## Imports

The Imports page takes what sources export, read in the background into the store:

- Strava: the zip from Settings → My Account → Download your account, or activities' original FIT, GPX or TCX files from Export Original, alone or zipped. Each activity's row, and each original file with a summary of the activity it recorded; a file found both alone and in the archive is kept once.
- Google Takeout: the zips of Google Health and Fit (choose zip, not tgz, when requesting it). Each Fit data point, session, daily and 15-minute activity total and activity file, and each row of Google Health's files, from heart rate and steps to sleep, exercises and device events. Settings, surveys, commerce and social files are skipped.

Importing again adds only what changed.

## Connections

Account → Connections links a person's account at a service whose API the server syncs from, every few hours and on Sync Now. Linking starts on that page or in the Android app, which opens it in a Custom Tab and gets the result back. Disconnecting revokes the server's access at the service; the records already synced stay.

- Google Health (the Google Health API): heart rate, HRV, SpO2, steps, distance, active minutes, exercises, sleep, the daily summaries, weight and the other body measurements. The first sync reads the whole history; later ones read the last three days again. The Google account must be signed in to the Google Health app. It's offered once `GOOGLE_HEALTH_CLIENT_ID` and `GOOGLE_HEALTH_CLIENT_SECRET` are set, for a Google Cloud OAuth client of type Web application, with the Google Health API enabled and `<APP_URL>/connections/google_health/callback` as its redirect URI.

## Measures

Sources record the same things under different names and units, and often the same steps twice. The server reads each of them into measures with one name and unit whichever source sent it: steps, distance, active energy, heart rate, resting heart rate, heart rate variability, breathing rate, SpO2 and weight, with sleeps and workouts beside them. A day is read from the one device or app with the most, never a sum of several, and copies of a workout or sleep are listed under one. The records themselves stay as their sources sent them; measures are worked out from them in the background, within moments of their arrival.

## MCP

An AI assistant can read a person's records at `<APP_URL>/mcp`, a remote MCP server that signs in with OAuth. Its tools are read-only and go from the whole to the single record:

- `overview`: the sources and when each last sent something, the measures, the raw kinds.
- `summary`: what happened on a day or over a range, and one range against another.
- `aggregate`: a measure, or any number in the raw records, by minute, hour, day, week or month.
- `list_sleep` and `list_activities`: nights and workouts, newest first.
- `describe_kind`, `query_records` and `get_record`: the records as their sources sent them, with a sleep's stages or the heart rate during a workout.

## Home

Home is a glance at the latest of what the warehouse holds from any source, in the reader's timezone:

- The latest night's sleep: how long, when, its stages over the night and the time in each.
- The latest day of steps, resting heart rate and heart rate variability, each with the two weeks up to it and the average of the week before.
- The latest activity with its route, heart rate and speed, and the activities before it.

It shows stored values and plain aggregates of them, such as sums and averages. It shows no scores and passes no judgement on a value.

## Deploying

vitals ships as a container image, `ghcr.io/dvjn/vitals`, for `linux/amd64` and `linux/arm64`, and as release tarballs of the binary and its assets. It needs PostgreSQL 18, and a TLS proxy in front: its cookies are sent over https only.

`deploy/compose.yaml` runs it with its Postgres on one host. In a folder with that file and `deploy/.env.example` copied to `.env`, fill in:

- `APP_URL`: the public https address. Requests for other hosts are refused.
- `APP_KEY`: made with `echo "base64:$(openssl rand -base64 32)"`. It encrypts sessions, connected accounts' tokens and the OIDC client secret saved under Admin, which can't be read without it.
- `POSTGRES_PASSWORD`: for the database beside it. Elsewhere, `DATABASE_URL` names the database.
- `TRUSTED_PROXIES`: the proxy's addresses as the container sees them, or `*` when only the proxy can reach the port. Without it, links and sign-in redirects come out as http.

```sh
docker compose up -d --wait
```

The app listens on `127.0.0.1:8000` for the proxy. Open it at once: the first visitor makes the first account, an admin. A proxy with a limit on request size or time needs room for imports, which can run to gigabytes.

The image's command, `start`, runs the migrations, then three roles, and exits when one stops, for the restart policy to bring them back. Each also runs alone, one per container, sharing the settings and the `storage` volume, with `migrate --force` before them:

- `serve`: the web server, on port 8000. `GET /up` answers `200` once it's up, and `vitals health` asks it from inside the container.
- `queue:work --concurrency=4`: imports, syncs and measures.
- `schedule:work`: the periodic syncs and cleaning up.

They stop on one `SIGTERM`. Jobs in progress hand back their work to go on later, which takes up to a minute, so give them that long (`stop_grace_period`; under systemd also `KillMode=mixed`).

### Backing up

Three things hold everything: the database, the `storage` volume, whose `app/private/raw-files` are the original activity files (`imports` there are uploads still being read, and `derived` can be made again), and `APP_KEY`. Take the database first, so every file it names is in the copy of the volume:

```sh
docker compose exec -T db pg_dump -U vitals -Fc vitals > vitals.dump
docker compose cp -a vitals:/app/storage - > storage.tar
cp .env vitals.env
```

To restore them into a new folder with `compose.yaml` and that `.env`:

```sh
docker compose up -d --wait db
docker compose exec -T db pg_restore -U vitals -d vitals --clean --if-exists --no-owner < vitals.dump
docker compose create vitals
docker compose cp -a - vitals:/app < storage.tar
docker compose up -d --wait
```

### Updating

Back up, since migrations only go forward, then set `VITALS_VERSION` in `.env` to the release, or leave it blank for the latest:

```sh
docker compose pull
docker compose up -d --wait
```

## Development

```sh
mise install
mise run dev     # Postgres, server, queue worker, scheduler, Vite
mise run dev:sso # the mock OIDC provider the default OIDC settings point at
mise run dev:google-health # a stand-in for Google Health with synthetic data, on 127.0.0.1:8121
mise run check   # gofmt, go vet, Go tests, TypeScript, lint
mise run android:check # the Android app's lint, unit tests and debug APK
mise run image   # the container image for this machine, as vitals:local
```

Postgres runs from `compose.yaml` on `127.0.0.1:54320`.

To link Google Health against the stand-in, set `GOOGLE_HEALTH_CLIENT_ID` and `GOOGLE_HEALTH_CLIENT_SECRET` to any pair for both, and point the server at it: `GOOGLE_HEALTH_AUTH_URL=http://127.0.0.1:8121/o/oauth2/v2/auth`, `GOOGLE_HEALTH_TOKEN_URL=http://127.0.0.1:8121/token`, `GOOGLE_HEALTH_REVOKE_URL=http://127.0.0.1:8121/revoke`, `GOOGLE_HEALTH_API_URL=http://127.0.0.1:8121`. Its consent screen approves at once.
