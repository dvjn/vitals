# vitals

A personal health warehouse: one store for activity, heart rate, sleep and other health data from several sources, keeping every revision of each record as its source sent it.

## Layout

- `server/`: the warehouse, a Laravel Go app on PostgreSQL with an Inertia and React frontend.

## Development

```sh
mise install
mise run dev     # Postgres, server, queue worker, Vite
mise run dev:sso # the mock OIDC provider the default OIDC settings point at
mise run check   # gofmt, go vet, Go tests, TypeScript, lint
```

Postgres runs from `compose.yaml` on `127.0.0.1:54320`.
