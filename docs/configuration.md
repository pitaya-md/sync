# Configuration

Pitaya Sync is configured only through environment variables with the `PITAYA_` prefix (plus
`PORT`). There is no config file. Invalid values and unsafe combinations fail at boot with one
message for each problem, which names the variable.

Most deployments only need the high-level keys below. Each one expands into a preset of
fine-grained values; any fine-grained variable you set explicitly always wins over the preset.
[`.env.example`](../.env.example) is the reference for a Render or self-hosted deployment.

On boot the server logs one `configuration` line with the effective deployment, bus, migration
mode, pool size, proxy mode, protection level, tenancy, vault quota, mail driver, storage backend,
registration mode, enabled features, log level, whether OTLP export is on, max file size and max JSON body. Risky combinations are
logged as warnings before it.

## Operator commands

`pitaya-sync config` prints every setting, its effective value and whether it came from the
environment, a secret file, a preset or the default. Secret values print as `***`.
`pitaya-sync config --check` loads and validates the configuration and prints `ok`.
`pitaya-sync doctor` checks the configuration, the database, its migrations, whether
`PITAYA_VAULT_KEY_SECRET` opens the Standard vaults, the storage and its free space, whether the public
URL reaches this server, and mail. It also prints the boot warnings.
`pitaya-sync healthcheck` exits 0 when the local `/ready` endpoint returns 200.
Add `--json` to `config` or `doctor` for machine-readable output.

## Secret files

These variables can be read from a file instead, which suits Docker secrets and mounted
Kubernetes secrets:

- `PITAYA_AUTH_ACCESS_TOKEN_SECRET`
- `PITAYA_VAULT_KEY_SECRET`
- `PITAYA_DATABASE_URL`
- `PITAYA_STORAGE_ACCESS_KEY`
- `PITAYA_STORAGE_SECRET_KEY`
- `PITAYA_MAIL_PASSWORD`
- `PITAYA_MAIL_RESEND_API_KEY`
- `PITAYA_GITHUB_CLIENT_SECRET`
- `PITAYA_SUBSCRIPTION_STRIPE_SECRET_KEY`
- `PITAYA_SUBSCRIPTION_STRIPE_WEBHOOK_SECRET`

Set `<NAME>_FILE` to the file path, for example
`PITAYA_DATABASE_URL_FILE=/run/secrets/database_url`. One trailing line ending is removed.
Setting both `<NAME>` and `<NAME>_FILE`, pointing at a missing file, or pointing at an empty
file fails at boot. Other variables have no `_FILE` form.

## High-level keys

| Variable | Values | Default | Effect |
|----------|--------|---------|--------|
| `PITAYA_DEPLOYMENT` | `single`, `cluster` | `single` | Bus, migrations and pool sizing (see [Deployment](#deployment)) |
| `PITAYA_PROXY` | `none`, `render`, `cloudflare`, `hops:N` | `none` | Where the real client IP comes from (see [Client IP](#client-ip)) |
| `PITAYA_PROTECTION` | `off`, `standard`, `strict` | `standard` | Rate limits, body limits, upload and connection caps (see [Protection](#protection)) |
| `PITAYA_FEATURES` | comma list of `collab`, `avatars`, `guests`, `public_links`, `agents` | `collab,avatars,guests,public_links,agents` | Optional features (see [Features](#features)) |
| `PITAYA_TENANCY_MODE` | `single`, `multi` | `single` | `multi` enforces vault quotas, account caps and bills sync by the vault owner |
| `PITAYA_TENANCY_DEFAULT_VAULT_QUOTA` | size such as `500MiB`, `1GiB`, `0` | `0` (single), `1GiB` (multi) | Quota stored on every new vault |
| `PITAYA_MAIL_DRIVER` | `none`, `log`, `smtp`, `resend` | `none` | Email delivery (see [Mail](#mail)) |
| `PITAYA_AUTH_REGISTRATION_MODE` | `open`, `first-user`, `closed` | `open` | Who can sign up |
| `PITAYA_VAULT_CREATION` | `everyone`, `admins` | `everyone` | `admins` lets only the instance admin (first user) create vaults |

Sizes accept a plain byte count or a number with `B`, `KB`, `MB`, `GB`, `TB` (powers of 1000) or
`KiB`, `MiB`, `GiB`, `TiB` (powers of 1024).

### Deployment

| | `single` | `cluster` |
|---|---|---|
| Event bus | In memory; no `LISTEN` connection | PostgreSQL `LISTEN/NOTIFY` (`pitaya_signals`, `sync_events`) |
| Collab presence | In memory | `collab_presence` table, shared by every replica |
| Migrations | Run on boot (`PITAYA_DATABASE_MIGRATE_ON_START=true`) | Run `pitaya-sync migrate up` before rolling out |
| Pool (`MAX_CONNS` / `MIN_CONNS`) | 5 / 0 | 10 / 1 |
| `PITAYA_DATABASE_MAX_CONN_IDLE_TIME` | 2m | 30m |
| Background job locks | None (only one process) | Transaction-scoped advisory locks |

`single` is for exactly one process. Running two `single` replicas against the same database
splits SSE, collab and access revocations between them. `cluster` supports any number of replicas
behind a load balancer without sticky sessions; when the `LISTEN` connection reconnects, each
replica catches up on missed sync events and rechecks access.

Setting `PITAYA_DATABASE_MIGRATE_ON_START=true` with `cluster` is allowed but logs a warning,
because every replica would migrate on boot.

### Client IP

Per-IP rate limits, login throttling and the request log use the resolved client IP.

| Value | Source |
|-------|--------|
| `none` | The TCP peer address. A warning is logged once if requests carry `X-Forwarded-For` |
| `render` | Same as `hops:1` |
| `cloudflare` | `CF-Connecting-IP`; falls back to the peer address |
| `hops:N` (1-10) | The Nth address from the right of `X-Forwarded-For`, i.e. the one appended by the outermost of N trusted proxies |

Only set a proxy mode when the proxy is the only way to reach the server, otherwise clients can
forge the header. Proxy trust is set only with `PITAYA_PROXY`.

### Protection

`PITAYA_PROTECTION` picks a preset. `off` disables every limiter, concurrency cap, upload budget
and login throttle, keeping only body and size limits. Rates are tokens per second with a burst
bucket; per-user limits fall back to the client IP for anonymous requests.

| Setting | Variable | `off` | `standard` | `strict` |
|---------|----------|-------|------------|----------|
| Per-IP requests (rate / burst) | `PITAYA_RATE_LIMIT_REQUESTS_PER_SECOND` / `_BURST` | off | 20 / 60 | 10 / 30 |
| Sensitive per-IP (prelogin, register, login, password, email, key setup, invite preview and decline) | `PITAYA_RATE_LIMIT_SENSITIVE_REQUESTS_PER_SECOND` / `_BURST` | off | 0.2 / 5 | 0.1 / 3 |
| Registrations per hour per IP (codes sent, when the email is confirmed first) | `PITAYA_PROTECTION_REGISTRATIONS_PER_HOUR` | off | 5 | 2 |
| Per-user reads (GET/HEAD) | `PITAYA_PROTECTION_USER_READ_PER_SECOND` / `_BURST` | off | 50 / 100 | 20 / 40 |
| Per-user writes | `PITAYA_PROTECTION_USER_WRITE_PER_SECOND` / `_BURST` | off | 20 / 60 | 8 / 20 |
| Per-user heavy routes (overviews, first list page, share publish, template writes) | `PITAYA_PROTECTION_USER_HEAVY_PER_SECOND` / `_BURST` | off | 1 / 5 | 0.5 / 3 |
| Public pages per IP (avatars, invite, share, template pages) | `PITAYA_PROTECTION_PUBLIC_PER_SECOND` / `_BURST` | off | 10 / 30 | 5 / 15 |
| Concurrent uploads per instance | `PITAYA_PROTECTION_MAX_CONCURRENT_UPLOADS` | off | 4 | 2 |
| Concurrent uploads per user | `PITAYA_PROTECTION_MAX_CONCURRENT_UPLOADS_PER_USER` | off | 2 | 1 |
| Concurrent batch downloads per user (each batch also streams at most 16 MiB in flight) | `PITAYA_PROTECTION_MAX_CONCURRENT_BATCHES_PER_USER` | off | 1 | 1 |
| Upload bytes per user per hour | `PITAYA_PROTECTION_UPLOAD_BYTES_PER_HOUR` | off | 500 MiB | 200 MiB |
| Max delta size | `PITAYA_PROTECTION_MAX_DELTA_BYTES` | 4 MiB | 1 MiB | 1 MiB |
| SSE streams per user (vault streams and account streams are counted apart, each up to this number) | `PITAYA_PROTECTION_MAX_SSE_PER_USER` | off | 8 | 4 |
| SSE streams per instance (both kinds together: a device with one open vault holds 2, so 300 serves about 150 devices) | `PITAYA_PROTECTION_MAX_SSE_TOTAL` | off | 300 | 150 |
| Collab sockets per user | `PITAYA_PROTECTION_MAX_COLLAB_PER_USER` | off | 16 | 8 |
| Collab messages per socket (rate / burst) | `PITAYA_PROTECTION_COLLAB_MESSAGES_PER_SECOND` / `_BURST` | off | 50 / 200 | 30 / 100 |
| Failed logins before lockout (per email + IP) | `PITAYA_PROTECTION_LOGIN_FAILURES_BEFORE_LOCKOUT` | off | 5 | 3 |
| Concurrent bcrypt operations | `PITAYA_PROTECTION_MAX_CONCURRENT_PASSWORD_HASHES` | 4 | 2 | 1 |
| Max tracked limiter keys (LRU) | `PITAYA_PROTECTION_RATE_LIMIT_MAX_KEYS` | 50000 | 50000 | 20000 |
| Max JSON body | `PITAYA_SERVER_MAX_JSON_BODY` | 32 MiB | 2 MiB | 1 MiB |
| Max upload body | `PITAYA_SERVER_MAX_UPLOAD_BODY` | 100 MiB | 25 MiB | 10 MiB |
| Max file size | `PITAYA_SYNC_MAX_FILE_SIZE` | 100 MiB | 25 MiB | 10 MiB |

Notes:

- A value of `0` disables that limiter or cap. `PITAYA_PROTECTION_RATE_LIMIT_MAX_KEYS` must be at
  least 1000, and `MAX_DELTA_BYTES` and `MAX_CONCURRENT_PASSWORD_HASHES` must be positive.
- The login lockout starts at 1 minute once the threshold is reached and doubles with each further
  failure, up to 1 hour. A successful login clears it.
- Byte variables take plain byte counts (for example `26214400` for 25 MiB).
- Concurrency and stream caps are tracked per instance. The effective values are published in
  `GET /meta/v1/capabilities` under `limits`; see [docs/api.md](api.md#get-metav1capabilities)
  for the status codes each limit returns.

### Features

`PITAYA_FEATURES` lists the optional features that are on. When the variable is set, everything
not listed is off; `PITAYA_FEATURES=` (empty) turns every optional feature off. A disabled feature's
routes answer `404 {"code":"feature_disabled"}` and its background jobs are not started.

| Feature | Default | Effect when off |
|---------|---------|-----------------|
| `collab` | on | Collab WebSocket, tickets, peers and presence routes are disabled |
| `avatars` | on | Avatar routes are disabled and `avatar_url` is empty |
| `guests` | on | Guest invites and the `guest` role are disabled; existing guests lose access |
| `public_links` | on | Share routes, `/s/{id}`, `/share/v1/{id}` and public template routes are disabled |
| `agents` | on | Agent access routes are disabled and agent tokens are refused |

### Observability

Traces and metrics leave the process only when an OTLP endpoint is set. Without one, the server
still writes structured logs to stderr and does not export telemetry.

| Variable | Default | Description |
|----------|---------|-------------|
| `PITAYA_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | unset | Collector or backend base URL. Enables trace and metric export |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | unset | Trace endpoint when it differs from the shared endpoint |
| `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` | unset | Metric endpoint when it differs from the shared endpoint |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` | `grpc` or `http/protobuf` |
| `OTEL_EXPORTER_OTLP_HEADERS` | unset | Comma-separated `key=value` headers, for example an API key |
| `OTEL_SERVICE_NAME` | `pitaya-sync` | Service name attached to exported traces and metrics |
| `OTEL_TRACES_SAMPLER` | `parentbased_always_on` | Standard OpenTelemetry sampler name |
| `OTEL_TRACES_SAMPLER_ARG` | `1` | Ratio used by `traceidratio` and `parentbased_traceidratio` |
| `OTEL_SDK_DISABLED` | `false` | `true` disables export even when an endpoint is set |

Point the endpoint at Grafana, Datadog, Honeycomb, an OpenTelemetry Collector, or a Prometheus
OTLP receiver. Logs stay on stderr as JSON in production; each request log carries `request_id`
and, when a trace is active, `trace_id` and `span_id`.

### Tenancy

`PITAYA_TENANCY_DEFAULT_VAULT_QUOTA` is written to each new vault as `storage_quota_bytes`;
instance admins can change it per vault with `PATCH /vaults/v1/{id}`. Quotas are enforced
(`507 quota_exceeded`) in `multi` mode.

In `multi` mode these account caps apply (`403 limit_reached` when exceeded). In `single` mode
they default to `0` (unlimited) but explicit values still apply.

| Variable | `multi` default |
|----------|-----------------|
| `PITAYA_TENANCY_MAX_VAULTS_PER_USER` | 10 |
| `PITAYA_TENANCY_MAX_DEVICES_PER_USER` | 10 |
| `PITAYA_TENANCY_MAX_PENDING_INVITES_PER_VAULT` | 50 |
| `PITAYA_TENANCY_MAX_SHARES_PER_VAULT` | 200 |

### Mail

| Driver | Required variables |
|--------|--------------------|
| `none` | None. Email verification, password reset by email and email-addressed invites are off; invite links and `pitaya-sync reset-link <email>` still work |
| `log` | None. Messages are printed to the server log (development) |
| `smtp` | `PITAYA_MAIL_HOST`, `PITAYA_MAIL_PORT`, `PITAYA_MAIL_FROM`; optional `PITAYA_MAIL_USERNAME`, `PITAYA_MAIL_PASSWORD`, `PITAYA_MAIL_TLS_MODE` |
| `resend` | `PITAYA_MAIL_RESEND_API_KEY`, `PITAYA_MAIL_FROM`; optional `PITAYA_MAIL_RESEND_URL` |

`PITAYA_FEATURE_EMAIL_VERIFICATION` and `PITAYA_FEATURE_PASSWORD_RESET` default to `auto` (on when
the driver is not `none`). Setting either to `true` with `PITAYA_MAIL_DRIVER=none` fails at boot.

## Boot checks

- `PITAYA_AUTH_ACCESS_TOKEN_SECRET` must be at least 32 characters and not a published default
  (`change-me-in-production`, `dev-only-change-this-token-secret-32`). A weak secret fails boot in
  every environment, except outside production when the public URL is `localhost`/`127.0.0.1`/`::1`
  or `PITAYA_USE_FAKE_REPOS=true`, where it only logs a warning. Generate one with
  `openssl rand -hex 32`.
- `PITAYA_CORS_ALLOW_CREDENTIALS=true` with `PITAYA_CORS_ALLOWED_ORIGINS=*` fails boot.
- In production (`PITAYA_SERVER_ENV=production`): the development database URL, fake repositories
  and a `localhost` public URL are rejected; subscriptions require the three Stripe values
  and `PITAYA_SERVER_SITE_URL`; the Discord webhook must be a `https://discord.com/api/webhooks/` URL.
- `disk` keeps the blobs in a folder and uses no other storage variable. With `cluster`, every replica must
  share that folder.
- Remote storage (`r2`, `s3`) requires credentials and an existing bucket. R2 endpoints must end
  with `.r2.cloudflarestorage.com`, use SSL, and region `auto` or `us-east-1`.

## Fine-grained variables

Every variable below overrides the value derived from the high-level keys when set. "Preset" means
the default comes from `PITAYA_DEPLOYMENT` or `PITAYA_PROTECTION` as listed above.

### Server

| Variable | Default | Description |
|----------|---------|-------------|
| `PITAYA_SERVER_ENV` | `development` | `development` or `production` |
| `PITAYA_SERVER_HOST` | `0.0.0.0` | Bind address |
| `PITAYA_SERVER_PORT` | `8080` | Listen port; when unset, `PORT` is used if present |
| `PITAYA_SERVER_PUBLIC_URL` | `http://localhost:<port>` | Public base URL for email and invite links (required in production) |
| `PITAYA_SERVER_SITE_URL` | | Origin of a website, such as `https://example.com`, that shows the signed-in account and gets the person back after `/account?return_to=`. It must share the registrable domain of the server, or browsers do not send the cookie. Empty turns this off |
| `PITAYA_GITHUB_CLIENT_ID` | | Client ID of a GitHub App. Turns on the GitHub connection and the public profiles. Needs `PITAYA_SERVER_SITE_URL`, and the App must have `<site>/account/github` as its callback URL. The App needs no permission |
| `PITAYA_GITHUB_CLIENT_SECRET` | | Client secret of the GitHub App |
| `PITAYA_GITHUB_URL` | `https://github.com` | Where people sign in to GitHub |
| `PITAYA_GITHUB_API_URL` | `https://api.github.com` | Where the server reads the GitHub account |
| `PITAYA_SERVER_SHUTDOWN_TIMEOUT` | `15s` | Graceful shutdown timeout |
| `PITAYA_SERVER_READ_TIMEOUT` | `15s` | HTTP read timeout |
| `PITAYA_SERVER_READ_HEADER_TIMEOUT` | `5s` | HTTP header read timeout |
| `PITAYA_SERVER_IDLE_TIMEOUT` | `60s` | HTTP idle timeout |
| `PITAYA_SERVER_DRAIN_DELAY` | `0s` | Time `/ready` reports 503 before streams are closed on shutdown |
| `PITAYA_SERVER_MAX_JSON_BODY` | preset | Max request body for JSON routes, in bytes |
| `PITAYA_SERVER_MAX_UPLOAD_BODY` | preset | Max body for snapshot and share uploads, in bytes |
| `PITAYA_CORS_ALLOWED_ORIGINS` | `*` | Comma-separated browser origins |
| `PITAYA_CORS_ALLOW_CREDENTIALS` | `false` | Credentialed CORS; requires explicit origins |
| `PITAYA_LOG_LEVEL` | `info` | Minimum log level: `debug`, `info`, `warn` or `error` |

### Database

| Variable | Default | Description |
|----------|---------|-------------|
| `PITAYA_DATABASE_URL` | `postgres://pitaya:pitaya@localhost:5432/pitaya_sync?sslmode=disable` | PostgreSQL connection string |
| `PITAYA_DATABASE_MAX_CONNS` | preset (5 / 10) | Pool max |
| `PITAYA_DATABASE_MIN_CONNS` | preset (0 / 1) | Pool min; cannot exceed max |
| `PITAYA_DATABASE_MAX_CONN_LIFETIME` | `1h` | Max connection lifetime |
| `PITAYA_DATABASE_MAX_CONN_IDLE_TIME` | preset (2m / 30m) | Idle connection timeout |
| `PITAYA_DATABASE_MIGRATE_ON_START` | preset (true / false) | Run migrations before serving |
| `PITAYA_DATABASE_MIGRATIONS_PATH` | | Optional golang-migrate source URL; empty uses the embedded migrations |

### Auth

| Variable | Default | Description |
|----------|---------|-------------|
| `PITAYA_AUTH_ACCESS_TOKEN_SECRET` | none usable | JWT signing secret (see [Boot checks](#boot-checks)) |
| `PITAYA_AUTH_ACCESS_TOKEN_EXPIRY` | `15m` | Access token lifetime |
| `PITAYA_AUTH_REFRESH_TOKEN_EXPIRY` | `2160h` | Refresh token lifetime (90 days) |
| `PITAYA_AUTH_ISSUER` | `pitaya-sync` | JWT issuer, checked on validation |
| `PITAYA_AUTH_REGISTRATION_MODE` | `open` | `open`, `first-user` or `closed` |
| `PITAYA_VAULT_KEY_SECRET` | derived outside production | Wraps managed vault keys. Required in production, at least 32 characters. Outside production an empty value derives a key from `PITAYA_AUTH_ACCESS_TOKEN_SECRET` and logs a warning |

### Rate limits and protection

`PITAYA_RATE_LIMIT_REQUESTS_PER_SECOND`, `PITAYA_RATE_LIMIT_BURST`,
`PITAYA_RATE_LIMIT_SENSITIVE_REQUESTS_PER_SECOND`, `PITAYA_RATE_LIMIT_SENSITIVE_BURST` and every
`PITAYA_PROTECTION_*` variable in the [Protection](#protection) table. All default to the preset.

### Storage

| Variable | Default | Description |
|----------|---------|-------------|
| `PITAYA_STORAGE_BACKEND` | `local` | `local` (SeaweedFS/MinIO, creates the bucket), `disk`, `r2` or `s3` |
| `PITAYA_STORAGE_PATH` | | Full path of the folder that holds the blobs, required for `disk`. In a container it must be a volume |
| `PITAYA_STORAGE_ENDPOINT` | `localhost:9000` (local) | S3 API endpoint; a scheme sets SSL |
| `PITAYA_STORAGE_ACCESS_KEY` / `_SECRET_KEY` | `minioadmin` (local) | Credentials, required for `r2`/`s3` |
| `PITAYA_STORAGE_BUCKET` | `pitaya-snapshots` | Snapshot bucket |
| `PITAYA_STORAGE_REGION` | `auto` (r2), `us-east-1` | Region |
| `PITAYA_STORAGE_MAX_CONCURRENT_REQUESTS` | `64` | Storage requests one process runs at once; the rest wait, and `0` removes the limit |

### Sync

| Variable | Default | Description |
|----------|---------|-------------|
| `PITAYA_SYNC_MAX_FILE_SIZE` | preset | Max snapshot size in bytes (0 disables the check) |
| `PITAYA_SYNC_MAX_DELTAS_BEFORE_SNAPSHOT` | `10` | Deltas before `needs_snapshot` (0 disables) |
| `PITAYA_SYNC_MAX_DELTA_SIZE_RATIO` | `0.5` | Accumulated delta bytes / last snapshot size before `needs_snapshot` (0 disables) |
| `PITAYA_SYNC_MAX_SNAPSHOTS_PER_FILE` | `50` | Snapshot versions kept per file (0 disables pruning) |
| `PITAYA_SYNC_EVENT_RETENTION` | `720h` | Sync event retention; older cursors get `410 cursor_expired` |

### Collab

| Variable | Default | Description |
|----------|---------|-------------|
| `PITAYA_COLLAB_MAX_PEERS_PER_ROOM` | `10` | Max peers per collab room |
| `PITAYA_COLLAB_FLUSH_INTERVAL` | `2s` | How often buffered Yjs updates are flushed to the database |
| `PITAYA_COLLAB_MAX_BUF_BYTES` | `4194304` | Buffered update bytes per room, and unread payload bytes per connection |

### Mail

| Variable | Default | Description |
|----------|---------|-------------|
| `PITAYA_MAIL_DRIVER` | `none` | `none`, `log`, `smtp` or `resend` |
| `PITAYA_MAIL_FROM` | `Pitaya <no-reply@localhost>` | Sender address |
| `PITAYA_MAIL_RESEND_API_KEY` | | Resend API key |
| `PITAYA_MAIL_RESEND_URL` | `https://api.resend.com/emails` | Resend endpoint |
| `PITAYA_MAIL_HOST` / `_PORT` | / `587` | SMTP server |
| `PITAYA_MAIL_USERNAME` / `_PASSWORD` | | SMTP credentials |
| `PITAYA_MAIL_TLS_MODE` | `starttls` | `starttls`, `tls` (implicit, port 465) or `none` |
| `PITAYA_MAIL_TIMEOUT` | `15s` | SMTP and Resend request timeout |
| `PITAYA_FEATURE_EMAIL_VERIFICATION` | `auto` | `auto`, `true` or `false` |
| `PITAYA_FEATURE_PASSWORD_RESET` | `auto` | `auto`, `true` or `false` |

### Other

| Variable | Default | Description |
|----------|---------|-------------|
| `PITAYA_AVATAR_MAX_BYTES` | `5242880` | Max avatar upload |
| `PITAYA_AVATAR_SIZE` | `256` | Avatar output size in pixels (32-1024) |
| `PITAYA_JOBS_SWEEP_INTERVAL` | `1h` | Safety sweep of the blob janitor (it is also kicked after each commit that queues work); at least `1s` |
| `PITAYA_SUBSCRIPTION_ENABLED` | `false` | Stripe subscription enforcement and Free/Dragon plan ceilings |
| `PITAYA_SUBSCRIPTION_STRIPE_SECRET_KEY` / `_PRICE_ID` / `_WEBHOOK_SECRET` | | Required in production when subscriptions are enabled |
| `PITAYA_SUBSCRIPTION_CACHE_TTL` | `60s` | Positive entitlement cache lifetime |
| `PITAYA_SUBSCRIPTION_RENEWAL_GRACE` | `48h` | Grace after each billing period |
| `PITAYA_SUBSCRIPTION_FREE_STORAGE` | `100MiB` | Free plan storage across vaults the account owns |
| `PITAYA_SUBSCRIPTION_DRAGON_STORAGE` | `1GiB` | Dragon plan storage across vaults the account owns |
| `PITAYA_SUBSCRIPTION_FREE_VAULTS` | `3` | Free plan owned-vault ceiling |
| `PITAYA_SUBSCRIPTION_DRAGON_VAULTS` | `5` | Dragon plan owned-vault ceiling |
| `PITAYA_SUBSCRIPTION_FREE_DEVICES` | `5` | Free plan device ceiling |
| `PITAYA_SUBSCRIPTION_DRAGON_DEVICES` | `8` | Dragon plan device ceiling |
| `PITAYA_DEVOPS_DISCORD_WEBHOOK_URL` | | Optional Discord webhook for account, auth and billing notifications |
| `PITAYA_DEVOPS_DISCORD_USERNAME` | `Pitaya DevOps` | Webhook display name |
| `PITAYA_DEVOPS_DISCORD_TIMEOUT` | `5s` | Webhook timeout |
| `PITAYA_USE_FAKE_REPOS` | `false` | In-memory repositories (development and tests only; rejected in production) |
