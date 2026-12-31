# vitals

A personal health warehouse. It collects activity, heart rate, sleep and other health data from the services and devices that hold it, keeps every record as its source sent it, and reads them all into one set of measures.

```mermaid
flowchart LR
    subgraph live[Synced]
        gh[Google Health]
        hc[Health Connect]
    end
    subgraph files[Imported]
        st[Strava archive]
        to[Google Takeout]
        fit[FIT, GPX and TCX files]
    end
    subgraph future[Future]
        ga[Garmin]
        ah[Apple Health]
        sh[Samsung Health]
    end

    subgraph vitals[vitals]
        direction TB
        raw[(Raw records<br/>every revision)] --> measures[(Measures<br/>one name and unit)]
    end

    subgraph out[Reading it]
        direction TB
        home[Home]
        mcp[AI assistants<br/>over MCP]
    end

    gh -->|API| raw
    hc -->|Android app| raw
    files -->|upload| raw
    future -.-> raw
    measures --> home
    measures --> mcp
    raw --> mcp

    classDef planned stroke-dasharray: 5 5
    class ga,ah,sh,future planned
```

## What it does

- **Syncs** Google Health through its API every few hours, and the phone's Health Connect records through the Android app, history included.
- **Imports** a Strava archive, Google Takeout zips of Google Health and Fit, and single activity files. Importing again adds only what changed.
- **Keeps everything.** A changed record is stored as a new revision beside the old one.
- **Lines sources up.** Steps, distance, active energy, heart rate, resting heart rate, heart rate variability, breathing rate, SpO2, weight, sleep and workouts each get one name and unit. A day comes from one device or app, so the same steps aren't counted twice, and copies of a workout or a night are listed once.
- **Shows the latest** on Home: last night's sleep, the day's steps and heart, and recent activities with their routes. It gives no scores or advice.
- **Answers AI assistants** at `<APP_URL>/mcp`, read-only and signed in with OAuth: overviews, comparisons and trends, down to the original record.
- **Signs people in** with a password or an OpenID Connect provider. Each person sees only their own data.

## Deploying

The image is `ghcr.io/dvjn/vitals`, for amd64 and arm64. It needs PostgreSQL 18 and a TLS proxy in front.

1. Put `deploy/compose.yaml` in a folder, with `deploy/.env.example` beside it as `.env`.
2. Fill in `APP_URL`, `APP_KEY`, `TRUSTED_PROXIES` and `POSTGRES_PASSWORD`; the comments there say how. Keep a copy of `APP_KEY`: saved sign-ins can't be read without it.
3. Start it with `docker compose up -d --wait`, and point the proxy at `127.0.0.1:8000`.
4. Open it at once: the first visitor makes the admin account.

To update, set `VITALS_VERSION` in `.env`, or leave it blank for the latest, then run `docker compose pull` and `docker compose up -d --wait`. Migrations only go forward.

### Connecting sources

- **Google Health:** in Google Cloud, enable the Google Health API and create an OAuth client of type Web application with the redirect URI `<APP_URL>/connections/google_health/callback`. Set `GOOGLE_HEALTH_CLIENT_ID` and `GOOGLE_HEALTH_CLIENT_SECRET`, then link the account under Account → Connections.
- **Health Connect:** install the release's APK on an Android 14 or newer phone and sign in to the server.
- **Strava:** upload the zip from Settings → My Account → Download your account.
- **Google Takeout:** request Google Health and Fit as zip, not tgz, and upload the zips.

## Development

The server is in `server/` (Laravel Go, Inertia, React), the Android app in `android/` (Kotlin, Compose).

```sh
mise install
mise run dev               # Postgres, server, queue worker, scheduler, Vite
mise run dev:sso           # a mock OIDC provider
mise run dev:google-health # a stand-in for Google Health with synthetic data
mise run check             # the server's checks
mise run android:check     # the Android app's checks
mise run image             # the container image, as vitals:local
```

To link the Google Health stand-in, set its client ID and secret to any values, and:

```sh
GOOGLE_HEALTH_AUTH_URL=http://127.0.0.1:8121/o/oauth2/v2/auth
GOOGLE_HEALTH_TOKEN_URL=http://127.0.0.1:8121/token
GOOGLE_HEALTH_REVOKE_URL=http://127.0.0.1:8121/revoke
GOOGLE_HEALTH_API_URL=http://127.0.0.1:8121
```

release-please keeps a release pull request open; merging it publishes the image, the server's tarballs and the signed APK.
