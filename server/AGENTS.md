# vitals server

This is a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind frontend built on ui-sdk.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, seeders, commands, schedule, listeners, jobs, and services.
- `routes/` — Route definitions (`web.go`).
- `handlers/` — Request handler packages organized by resource.
- `models/` — Database models (and `CurrentUser`).
- `stopping/` — Whether the queue worker was told to stop, for long jobs that can go on later.
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`; `OIDC` holds what the environment sets of the instance's OIDC provider, `GoogleHealth` the Google Health connection's OAuth client and endpoints.
- `actions/` — Domain operations shared by handlers: accounts and the instance-admin rule (`users.go`), the instance's OIDC settings (`instance_sso.go`), the raw record store (`rawrecords.go`).
- `archives/` — Readers of what people upload as imports (a Strava archive or activity files, a Google Takeout), and the summaries of activity files (`activities.go`), run by `jobs.RunImport`, and the tracks drawn from activity files (`tracks.go`).
- `activities/` — The activities read model: a person's activities as their files' stored summaries have them, and each one's track, cached.
- `warehouse/` — The raw store read for drawing and for MCP: the kinds a person holds (`kinds.go`), the latest sleep and days Home leads with (`highlights.go`), a daily kind's stored values (`dailies.go`), the kinds with their row counts and pages of a kind's records (`records.go`), and a kind's daily aggregates (`aggregates.go`).
- `oauth/` — The OAuth 2.1 authorization server: scopes, redirect URI rules, codes and tokens (`tokens.go`), and the `Bearer` middleware that lets a request through with an access token holding a scope.
- `mcpserver/` — The MCP server at `/mcp` and its read-only tools.
- `connections/` — A person's links to providers whose APIs the server syncs from: the `Provider` interface, linking, tokens and their refresh, disconnecting, and a sync run (`connections.go`); each provider in its own package (`googlehealth/`), and the list of them (`providers/`).
- `commands/` — Console commands and scheduled tasks.
- `jobs/` — Queued jobs.
- `events/` & `listeners/` — Application events and listeners.
- `database/` — Migrations, seeders, and factories.
- `handlers/lists/` — Search and paging for lists that can grow without bound.
- `resources/js/pages/` — Inertia React page components; `resources/js/layouts/` their frames (`AppShell`, `CentredShell`), `resources/js/components/shell/` the top bar and settings levels, `resources/js/components/ui/` the shared controls.
- `dev/mocksso/` — A development-only OpenID Connect provider that signs in as any of a few test people: `mise run dev:sso`, at the `OIDC_*` settings in the root `mise.toml`.
- `dev/mockgooglehealth/` — A development-only stand-in for Google's OAuth endpoints and the Google Health API, built from their documented requests and responses, with synthetic data: `mise run dev:google-health`, and the feature tests' provider.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.

## Commands

- Run every check: `mise run check` (from the repository root; one of them: `mise run check:<name>`)
- Run the app in development: `mise run dev`; the mock OIDC provider: `mise run dev:sso`; the Google Health stand-in: `mise run dev:google-health`
- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Accounts: with no users, `/login` makes the first account, which is an instance admin: through OIDC when it's configured (whatever auto-provisioning says), otherwise with a password. Instance admins (`users.is_admin`, `models.ManageInstance`) manage users and sign-in. The instance keeps at least one admin: admin changes and removals go through `actions.SetAdmin` and `actions.RemoveUser`, which refuse the last one; admins can't remove themselves. An account without a password signs in only through OIDC.
- With passwords off, the sign-in page is one Sign In button to the provider. Otherwise signing in asks for the email first (`signinemails`), with "Sign In with OIDC" under it once OIDC is configured. The email goes to the provider, with the email as `login_hint`, when the account has no password and OIDC is configured; otherwise it asks for the password (`signinpasswords`). An unknown email gets the password step, so the answer doesn't tell whether an account exists.
- Password sign-in (`actions.PasswordSignIn`, `AUTH_PASSWORDS`) goes off only while OIDC is configured; without a provider it stays on whatever the setting. While it's off, password sign-in and setting a password refuse, and the UI hides them (the shared `passwords` prop).
- OIDC: an identity (`user_identities`, by issuer and subject) signs in to its account. A new identity with a verified email links to the account using that email, or, with auto-provisioning on ("Create an account on first sign-in"), gets a new account.
- Sign-in settings are grouped by what they control. Admin → Sign-in (`adminsignin`) shows the methods (OIDC status, the password switch: `adminsigninpasswords`), the OIDC provider (`adminsigninprovider`, which refuses removal while password sign-in is set off), and new accounts (`adminsigninnewaccounts`, which needs a configured provider). Account → Sign-in (`accountsignin`) shows the password (`accountpasswords`) and the linked OIDC identities.
- Raw records (`actions.StoreRawRecords`) keep every revision of a source's record as it came, keyed by person, source, kind and the source's ID; content the same as the latest revision is skipped, so storing the same records again changes nothing. A source's original files (FIT, GPX, TCX) live unpacked once per person in `raw_files`, at `raw-files/<user>/<sha256[:2]>/<sha256>` on the default disk, the hash being of the unpacked bytes, and a record names its file as `"file": {"sha256", "name", "format"}`.
- Imports are a person's own: an upload (`/imports`, up to `SERVER_MAX_FILE_UPLOADS` files with no size limit; the server holds them in `TMPDIR` while they arrive) is stored on the default disk, each file in a numbered directory under the import's, and read by the queued `jobs.RunImport`, which needs a queue worker. Run the worker with room for several jobs (`queue:work --concurrency=4`, as in development), so a long import doesn't hold up the others. A person's imports of one kind are read one at a time, in upload order (`archives.Behind`), so each record's latest revision is the later upload's; others run side by side. Each uploaded zip is read as its entries, and each other file as itself. `archives.Run` stores records in batches, moving the import's counts and `position` (records stored) with each in one transaction, and deletes the uploads once the import is done or failed. The page polls while an import is queued or running.
- Strava takes its account archive, its activities' original files, or a zip of them, told apart by content: an `activities.csv` makes it an archive. Every original activity file is an `activity_file` record keyed by the SHA-256 of its unpacked bytes, so a file exported alone and the same file in an archive are one record; its payload holds the file and a `summary` of the activity (sport, start, times, distance, ascent, heart rate, samples, GPS; `archives/activities.go`), or `null` for a file that can't be read, which the import counts as unreadable. An archive's `activities.csv` rows are `activity` records by activity ID, naming their activity file under `file`. Without the list, an entry that isn't an activity file is skipped.
- A Takeout (`archives/takeout.go`) stores Fit's data points as `fit.<data type>` (without `com.google.`) keyed by data source, origin, start and end; its sessions as `fit.session`; its daily and 15-minute activity totals as `fit.daily_activity_metrics` and `fit.activity_metrics`; its activity files as `activity_file`; and each row of Google Health's CSV and JSON files as `health.<file name in snake case>` (`health.heart_rate`, `health.user_sleeps`, `health.device_events.<name>`). Rows with IDs of their own are keyed by them (`takeoutIDs`), others by their time, data source and setting fields, never by created or updated times, so a changed row is a new revision. Under one kind, a key seen before with other content gets `#2`, `#3`; a repeated row is stored once and counted unchanged. Settings, app state, surveys, commerce, notifications, social files and READMEs are skipped (`takeoutSkipped`), and other layouts get a kind from their path.
- The raw store takes a batch in two statements: one reads the latest revisions of the batch's records, one inserts the new revisions (`jsonb_to_recordset`). Imports send batches of 5,000.
- Home is the one page that shows the warehouse, a glance with nothing to open: highlight cards, then the latest activities. It shows stored values and plain aggregates of them (sums, averages, lowest and highest, counts, a span of days against another), and never a score or a judgement: nothing works out a readiness, strain, recovery or sleep score, none a source stored is shown, and no value is read as good or bad. Days are in the reader's timezone (`?tz=`, which the browser sends and the session keeps).
- The highlights (`warehouse.ReadHighlights`) are the latest night's sleep (the minutes asleep its row holds, its start and end, its stages over the night and each stage's time; of a night's several sleeps, one with stages over one without, then the longest) and the latest day of steps, resting heart rate and heart rate variability, each with the 14 days ending on it as bars and the average of the seven days before it. Steps are a day's sum of the minute counts of the one device or app with the most that day, since several count the same steps, or without minute counts the source's own daily count. Each reads a few weeks of one kind; a timezone goes to Postgres as each day's bounds, never by name.
- Under the highlights, the latest activity leads with its distance, summary and route beside its heart rate and speed, and the ones before it (`activities.Recent`) each open to theirs.
- Queries on `raw_records` go through its index by person, source, kind and time: a kind and a span of time each, the kinds found by stepping through the index (`warehouse.Kinds`). Nothing reads the store without naming the kind. Only counting reads a whole kind, through the index alone (`warehouse.Counts`), and its counts are cached until records are stored (`StoreRawRecords` forgets them).
- A tombstone keeps the time of the record it deletes, so a span of time finds it in place of the revisions before it.
- An activity is the latest revision of an `activity_file` record of any source that isn't deleted and whose summary could be read, named by the `activity` record of a Strava archive that holds its file, else by its file's name (for Google Fit's files, named by their times, the part after them). Its track (`archives.ReadTrack`) is its route, up to 200 points in a unit box, north up, and its heart rate and speed averaged over 120 equal slices of its time, with no other smoothing; a slice without samples takes its neighbour's value. Drawing reads the original file once and keeps the track as JSON on the default disk under `derived/tracks/v<version>/`; changing the track's shape bumps `trackVersion` so old ones are drawn again.
- An import survives its worker. A worker told to stop (`SIGTERM`) makes the import stop within seconds and go back to `queued` for the next one (`stopping.Told`; any long job that can go on later should ask); one that was killed loses its job's reservation within a minute, and another takes the import over while it's still `running`. Either way the run reads the uploads from the start, passes over the records up to `position` without storing them, and goes on from there, so a reader must give the same records in the same order each time; `checksum` tells when it doesn't, as after a change to the reader, and the import is then read again from its start. Each run takes the import with a `reader` token, and only the last to take it can store or record anything, so two never write at once.
- Reasons an import fails with are for people: an `archives.Problem` is shown as it is, and any other error is logged, tried again, and after three runs in a row that stored nothing (`stalls`) shown as `archives.ServerError`. Never put an error's own text on a page or in an API response. `archives.FailInterrupted`, which the scheduler runs every five minutes (`schedule:work` in development, a `schedule:run` cron entry in production), fails imports that haven't moved for 7 days, whose jobs were lost.
- An instance setting resolves from the environment first, then the `instance_settings` table, then its default (`actions.LoadInstanceSSO`). Secrets in the table are encrypted. One the environment sets shows locked: a disabled control with "Set by `VARIABLE`" as its hint. A section the environment sets whole shows `ReadOnly` (`why="Set by the environment"`) and a disabled Save.
- Behind a TLS proxy, set `TRUSTED_PROXIES` so redirects keep https.
- OAuth: the app is its own OAuth 2.1 authorization server, its issuer `APP_URL`, for MCP clients and the Android app. Apps register themselves (RFC 7591, `POST /oauth/register`, public clients only: `token_endpoint_auth_method` is `none`), with redirect URIs that are https, http to a loopback address (any port matches, RFC 8252), or a private-use scheme named like a reversed domain (`dev.dvjn.vitals:/oauth`). The authorization code flow takes PKCE with S256 only. `GET /oauth/authorize` sends a signed-out person through sign-in and back; then it shows the consent screen (`OAuth/Authorize`: the app's name, where it sends the person back, what it gets, Allow and Deny), unless the person approved the app for the same or more scopes before. Allow records the approval (`oauth_grants`, one per person and app, its scopes added to) and redirects with a code; Deny redirects with `error=access_denied`. Both carry `state` and `iss` (RFC 9207). The token endpoint (`POST /oauth/token`, form-encoded) trades a code (five minutes, once) for an access token (an hour) and a refresh token (60 days) that turns over on each use; a refresh token used twice revokes every token descended from its code. `POST /oauth/revoke` revokes a token and those descended with it (RFC 7009). Codes and tokens are stored as SHA-256 hashes; expired ones are pruned hourly. Account → Connected apps (`connectedapps`) lists a person's approvals; revoking one deletes it with its codes and tokens, so the app asks again.
- Scopes: `health:read` reads a person's records (MCP), `health:write` adds to them (the sync API). No scope asks for `health:read`. The server describes itself at `/.well-known/oauth-authorization-server` (RFC 8414), and the MCP endpoint at `/.well-known/oauth-protected-resource/mcp` (RFC 9728). A request without a usable token gets a 401, or a 403 for a token without the scope, with a `WWW-Authenticate: Bearer` challenge naming the error, the scope and, for MCP, the resource metadata.
- MCP: `/mcp` is a stateless streamable HTTP endpoint (the official Go SDK) taking a `health:read` token, for the token's person. Its tools are read-only and return stored values and plain aggregates, never scores: `list_kinds` (each source and kind with its row count, revisions and tombstones included, and first and last recorded time), `query_records` (one kind's records in a time range, oldest first, each at its latest revision with its payload, deleted ones left out, paged by an opaque cursor, up to 500 a page), `list_activities` (activities with their summaries, newest first, in an optional range), and `daily_aggregates` (count, sum, avg, min and max of a kind's numeric values per day in a timezone, up to 400 days, the values a top-level payload field or an SQL/JSON path such as `$.samples[*].beatsPerMinute`, or records counted with neither). An aggregate runs at most 30 seconds; a range too long for a dense kind fails asking for fewer days.
- Sync API: the Android app sends Health Connect records to `POST /api/health-connect/records` with a `health:write` token. They're stored as raw records of the source `health_connect`, their kind the record type in snake case (`heart_rate`, `steps`, `sleep_session`, `exercise_session`), their ID the record's `metadata.id`, their payload the record as JSON. A deletion is a tombstone of a record already held. Sending a batch again changes nothing. The request is JSON, at most 5,000 records and deletions together and 64 MiB:

  ```json
  {
    "records": [
      {
        "kind": "heart_rate",
        "id": "<metadata.id>",
        "recorded_at": "2026-03-01T08:00:00Z",
        "record": { "startTime": "2026-03-01T08:00:00Z", "samples": [{ "time": "2026-03-01T08:00:00Z", "beatsPerMinute": 61 }], "metadata": { "id": "<metadata.id>" } }
      }
    ],
    "deleted": [{ "kind": "steps", "id": "<metadata.id>" }]
  }
  ```

  Both lists may be left out. `kind` matches `^[a-z][a-z0-9_]{0,63}$`; `id` is 1 to 255 characters; `recorded_at` is an RFC 3339 time, the record's `time`, or `startTime` for one over an interval; `record` is a JSON object. Records are stored first, then deletions. A `200` answers with what the batch did:

  ```json
  { "created": 1, "changed": 0, "unchanged": 0, "deleted": 0 }
  ```

  `created` counts records new to the store, `changed` records whose content differs from their latest revision (a new revision), `unchanged` records the same as their latest revision and deletions of records not held or already deleted, `deleted` tombstones written. An invalid batch stores nothing and gets a `422` naming each field, such as `{"message": "…", "errors": {"records.0.recorded_at": ["The recorded_at must be an RFC 3339 time."]}}`; a missing or expired token a `401`, a token without `health:write` a `403`.
- Diagnostics: the Android app's debug build sends crash and diagnostic reports about itself to `POST /api/diagnostics` with a `health:write` token, 30 a minute per person, each a JSON object of at most 1 MiB whose `kind` is `crash`, `error` or `log`; its other fields (app and device versions, message, stack trace, breadcrumbs, logcat tail) are the app's own. They're kept as sent in `app_reports`, with the person and the OAuth client, and answered `201` with the report's `id`. Nothing shows them; read them from the database.
- Connections: a person links their account at a provider whose API the server syncs from (`connections`, one per person and provider, its access and refresh tokens encrypted with the app key). A provider is offered only when the environment configures its OAuth client; while none is, Account → Connections (`accountconnections`) tells instance admins which variables to set and the redirect URI, `<APP_URL>/connections/<provider>/callback`. `GET /connections/{provider}/link?return_to=` sends a signed-out person through sign-in and back, then to the provider with state and PKCE (S256), remembering in the session where to return: `return_to` is `/account/connections` (the default) or the Android app's `dev.dvjn.vitals:/connections`, nothing else, which the app opens in a Custom Tab. The callback (`connectionlinks`) trades the code for tokens, asks the provider whose account it is, and returns with `?provider=<id>&result=` `connected`, `not_linked`, `not_enabled` (the provider's API isn't enabled for the server's own OAuth project, which the connection's `last_error` explains), `denied` or `failed`; a state this session didn't start gets a `400`. Linking another account at the provider starts its sync over.
- A connection is `connected`, `not_linked` (the provider hasn't set the account up for its API; each sync checks again) or `relink` (the provider refused the refresh token; it syncs again once connected again). `connections.Sync` runs one sync when no other run holds the connection (`sync_started_at`, taken over after 30 minutes), refreshes an access token within a minute of expiring or on a `401`, and records `last_sync_at` or `last_error`, or both when some of the data couldn't be read (`connections.Incomplete`), which `last_error` names. A run reads history for ten minutes; `jobs.SyncConnection` queues the next while history remains. The scheduler (`jobs.QueueConnectionSyncs`, hourly) queues each connection not synced for three hours, except `relink` ones; Sync Now (`connectionsyncs`) queues one at once. Disconnecting revokes the refresh token at the provider, as far as it can, and deletes the connection; its records stay.
- Google Health (`connections/googlehealth`, `GOOGLE_HEALTH_CLIENT_ID` and `GOOGLE_HEALTH_CLIENT_SECRET`; `GOOGLE_HEALTH_AUTH_URL`, `_TOKEN_URL`, `_REVOKE_URL` and `_API_URL` point it elsewhere) asks for the `activity_and_fitness`, `health_metrics_and_measurements` and `sleep` read scopes, offline, with consent each time so Google sends a refresh token. Linking calls `users.getIdentity`; `400 ACCOUNT_NOT_LINKED` makes the connection `not_linked`. It lists each data type whose scope was granted (`dataTypes`) through `users.dataTypes.dataPoints.list`, filtered by time the way each kind of point takes it (an interval's start, a sample's physical time, a daily point's date, a sleep's end, an exercise's civil start), 10,000 points a page or 25 sessions. Every sync reads the last three days again, since the API can't list what changed; a data type's history is read once, window by window back from where the last run stopped (its cursor in `connections.cursors`), skipping ahead to the next older point after each window, until none is older. A filter names its data type in snake case. A data type that fails is logged and named in `last_error`, holds up no other, and is tried again by the next sync. Each point is a raw record of the source `google_health`, its kind the data type in snake case (`heart_rate`, `daily_resting_heart_rate`, `sleep`), its ID the point's own when the API names it, else its time (an interval's start and end) and a hash of its data source, its time its start, sample time or date, and its payload the point as returned. Requests go one at a time, at least 400 ms apart (an unverified app gets 2.5 a second per person), and a `429`, `503` or `504` is retried up to five times with exponential backoff and jitter, at least as long as `Retry-After`. It polls; there's no webhook endpoint.
- Connections API, for the Android app: `GET /api/connections` with a `health:read` token lists each provider the person can connect or has connected:

  ```json
  {
    "connections": [
      {
        "provider": "google_health",
        "name": "Google Health",
        "connected": true,
        "status": "connected",
        "syncing": false,
        "last_sync_at": "2026-03-01T08:00:00Z",
        "last_error": null,
        "link_url": "https://vitals.example/connections/google_health/link?return_to=dev.dvjn.vitals%3A%2Fconnections"
      }
    ]
  }
  ```

  `status` is `null` while not connected, `syncing` is whether a sync runs now, and `link_url` connects the provider (or connects it again) in a Custom Tab, returning to `dev.dvjn.vitals:/connections?provider=<id>&result=<result>`. `POST /api/connections/{provider}/sync` with a `health:write` token queues a sync: a `202` with `{"queued": true}`, a `404` for a provider not connected, a `409` for one to connect again, each with a `message`.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `ui-sdk` — Composing ui-sdk components, building ones it doesn't ship, and testing them. Pinned in `skills-lock.json`.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.

## UI SDK

Interactive components (popups, menus, listboxes, dialogs, keyboard navigation) are built with ui-sdk (`@ui-sdk/react`, `@ui-sdk/core`). Before using it, follow the `ui-sdk` skill, and read `node_modules/@ui-sdk/react/docs/llms.txt`. Wrap each ui-sdk component once in `resources/js/components/ui/`, styled with the design tokens in `resources/css/app.css`, and use the wrapper in pages.

## UI Conventions

- Look: bold and sporty. Barlow for body text; Barlow Condensed in italic capitals (`type-display`) for headings, buttons and headline numbers, and in spaced capitals (`type-label`) for labels and table heads. Both are bundled from `@fontsource`, so pages load nothing from other hosts; a new weight needs its import in `resources/css/app.css`. Near-black and white surfaces with volt (`accent`) as the one loud colour.
- Shapes: every corner is square; only true circles (route start and end points) are round. The card that leads a page has its bottom-right corner cut (`cut-corner`). Content sits on `card` surfaces (`card` in `components/ui/styles.ts`) over `bg`, separated by small gaps rather than borders.
- Sizes: `h-row` (36px) for nav, menu and list rows; `h-control` (40px) for buttons and inputs; `h-bar` (56px) for the top bar and dialog headers. Otherwise standard Tailwind steps; no bracketed pixel values.
- One 16px gutter (`px-4`). Layouts work at phone width with no horizontal page scroll.
- Colours come from the tokens in `resources/css/app.css` (`bg`, `card`, `fg`, `mute`, `line`, `soft`, `accent`, `accent-text`, `danger`, per measurement `hr`, `sleep`, `steps`, `run`, `hrv`, per kind of activity `walk`, `ride`, `other`, and per stage of sleep `stage-awake`, `stage-rem`, `stage-light`, `stage-deep`), which switch with the system's light or dark mode. Volt is unreadable as text on light surfaces: use `accent-text` for accent-coloured text.
- Keyboard focus is a 2px accent ring from `components/ui/styles.ts`: outside a button (`buttonRing`), inside the edge of links and rows (`focusRing`); an input's edge turns accent. Hover is a background highlight (`hover:bg-soft`), never a border change.
- Accent fill is for the primary button and the one card that leads a page. Danger is red text.
- Charts are hand-drawn SVG or positioned boxes in `components/warehouse/` and `components/activity/`, coloured by `currentColor` from a measurement's token. Each has a `role="img"` label saying what it holds and how it scaled what it draws.
- Icons are Lucide, size 16.
- The OpenID Connect sign-in is called "OIDC" in the UI; its button on the sign-in pages is just "Sign In".
- Wording is terse. Buttons are Title Case verbs; labels and hints are sentence case. An error says what's wrong, then what to do, and shows at its field.
- Every signed-in page is in `AppShell`. Its top bar (`components/shell/TopBar.tsx`) is one row at every width: the app's mark, which is the way Home; Import, the bar's one filled button, to Imports; and the person's initials, which open a menu of Account, Admin for instance admins, and Sign Out, with the current place in accent text. Under the bar comes the page's title in `type-display`, with its actions to the right. Pages before the app (sign-in, the first account) use `CentredShell`.
- Settings are two levels, each a `Section` (`components/shell/sections.ts`) its pages pass as `section`: Account (the person) and Admin (the instance). The level is the page's title and a place in the person's menu; its pages are underlined tabs under the title. A new settings page joins its level as a link in its `Section`.
- A settings page is `PageBody` with `PageSection`s, each a card: forms `md:max-w-sm`, lists in `Table`. A table row's actions are a "…" `Menu` in its last cell; one that needs input or a confirmation opens inline under the row, with Cancel, and a refusal shows there.
- A list that can grow without bound is never sent whole: its page gets one page of rows (`lists.PageSize`), narrowed by `?q=` (`lists.Search`, `lists.Matching`, `lists.Page`), and shows `ListSearch` and `Pager` (`components/ListTools.tsx`).
- A value to take elsewhere, such as a redirect URI, is a `CopyValue`.
- Forms use Inertia's `useForm`, with the submit button disabled while `processing`.
