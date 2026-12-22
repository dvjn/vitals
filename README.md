# vitals

A personal health warehouse: one store for activity, heart rate, sleep and other health data from several sources, keeping every revision of each record as its source sent it.

## Layout

- `server/`: the warehouse, a Laravel Go app on PostgreSQL with an Inertia and React frontend.

## Imports

The Imports page takes what sources export, read in the background into the store:

- Strava: the zip from Settings → My Account → Download your account, or activities' original FIT, GPX or TCX files from Export Original, alone or zipped. Each activity's row, and each original file with a summary of the activity it recorded; a file found both alone and in the archive is kept once.
- Google Takeout: the zips of Google Health and Fit (choose zip, not tgz, when requesting it). Each Fit data point, session, daily and 15-minute activity total and activity file, and each row of Google Health's files, from heart rate and steps to sleep, exercises and device events. Settings, surveys, commerce and social files are skipped.

Importing again adds only what changed.

## Home

Home shows what the warehouse holds, as stored. It works out no figures of its own: no totals, averages, scores or trends.

- A day, in the reader's timezone: a timeline of its heart rate, sleep and sleep stages, steps, distance, exercises, sessions and activity files on one time axis; the activities that started that day, each with its route and its heart rate and speed; the rows sources keep one of a day, such as resting heart rate and readiness, every field as stored; and every kind recorded that day with its rows by quarter hour.
- The month around it: which days hold records, and each daily value a source stored.
- The latest activities.
- Every kind held, by source: its records, deleted records and revisions, its first and latest record, and the months it has rows in.

Every kind opens its stored rows, a page at a time: each revision's payload as the source sent it.

## Development

```sh
mise install
mise run dev     # Postgres, server, queue worker, scheduler, Vite
mise run dev:sso # the mock OIDC provider the default OIDC settings point at
mise run check   # gofmt, go vet, Go tests, TypeScript, lint
```

Postgres runs from `compose.yaml` on `127.0.0.1:54320`.
