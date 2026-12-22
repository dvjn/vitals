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

Home is a glance at the latest of what the warehouse holds, in the reader's timezone:

- The latest night's sleep: how long, when, its stages over the night and the time in each.
- The latest day of steps, resting heart rate and heart rate variability, each with the two weeks up to it and the average of the week before.
- The latest activity with its route, heart rate and speed, and the activities before it.

It shows stored values and plain aggregates of them, such as sums and averages. It shows no scores and passes no judgement on a value.

## Records

Records lists every kind held, by source: its records, deleted records and revisions, its first and latest record, and the months it has rows in. Every kind opens its stored rows, a page at a time: each revision's payload as the source sent it.

A month opens a day of it: a timeline of the day's heart rate, sleep and sleep stages, steps, distance, exercises, sessions and activity files on one time axis; the activities that started that day; the rows sources keep one of a day, every field as stored; every kind recorded that day with its rows by quarter hour; and the month around it, with the days that hold records and each daily value a source stored.

## Development

```sh
mise install
mise run dev     # Postgres, server, queue worker, scheduler, Vite
mise run dev:sso # the mock OIDC provider the default OIDC settings point at
mise run check   # gofmt, go vet, Go tests, TypeScript, lint
```

Postgres runs from `compose.yaml` on `127.0.0.1:54320`.
