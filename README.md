# Pitaya Sync

This repository contains the Pitaya sync server. Endpoint documentation lives in
[docs/api.md](docs/api.md), and production self-hosting guidance lives in
[docs/self-hosting.md](docs/self-hosting.md).

## How to self host the sync or contribute to the project

Pitaya follow the idea of open source self hosting, so you can deploy the sync server yourself and configure it to work with your Pitaya instance, gaining total control over your data.

### Prerequisites

- You must have docker installed for a better experience, check the docs [here](https://docs.docker.com/engine/install/)
- If you are gonna contribute to the project, you must have go lang installed, check the doc [here](https://go.dev/doc/install)

### Installation

To run your own server, follow [Docker Compose](docs/self-hosting.md#docker-compose) in the self-hosting
guide. The steps below are only for development: the `docker-compose.yml` at the root has known passwords
and must not hold real notes.

First, you need to clone this repository and navigate to the sync directory:

```bash
git clone https://github.com/pitaya-md/sync.git
cd sync
```

Then, you can build the local development infra using Docker Compose:

```bash
docker compose up -d
```

This starts PostgreSQL, runs migrations, starts lightweight SeaweedFS S3-compatible storage, and starts
the sync server. The server is available at `http://localhost:8080`, and the local S3 endpoint is
available at `localhost:9000`.

You can check the sync server logs with:

```bash
docker logs pitaya-sync
```

### Local development env

Create a private `.env.local` when you need optional development credentials such as Stripe or
Discord DevOps webhooks:

```bash
cp .env.local.example .env.local
```

`make run`, `make docker-up`, `make docker-down`, and `make docker-reset` load `.env.local` by
default. You can point Make at another file with `ENV_FILE`:

```bash
make ENV_FILE=.env.stripe docker-up
```

If you run Docker Compose directly, pass the file explicitly:

```bash
docker compose --env-file .env.local up -d
```

### Storage

The sync server has one storage backend choice.

```bash
PITAYA_STORAGE_BACKEND=local # local SeaweedFS (S3 API) for development
PITAYA_STORAGE_BACKEND=r2    # Cloudflare R2 for production
PITAYA_STORAGE_BACKEND=s3    # generic S3-compatible storage
```

For host development with the local S3 container, run Docker Compose and start the server normally:

```bash
docker compose up -d postgres s3
make run
```

If the desktop app wants to start or configure a local sync server, it only needs to pass
`PITAYA_STORAGE_BACKEND=local` plus endpoint overrides when needed. The desktop still talks to the
sync server through the HTTP URL, usually `http://localhost:8080`.

### Production self-hosting

The reference deployment is a Render web service (the released image) with Neon PostgreSQL, Cloudflare
R2 for encrypted snapshots and Resend for email. [`render.yaml`](render.yaml) is the Render
Blueprint, [`.env.example`](.env.example) lists every value it needs, and
[docs/self-hosting.md](docs/self-hosting.md) walks through the setup step by step.

The same image runs anywhere Docker does (`ghcr.io/pitaya-md/sync`), and
`pitaya-sync init` writes the files that [bring it up](docs/self-hosting.md#docker-compose) with its database, HTTPS and
backups. A single box on a private
network only needs `PITAYA_DEPLOYMENT=single` and a PostgreSQL database; several replicas behind a
load balancer use `PITAYA_DEPLOYMENT=cluster`. Both setups are covered in
[docs/self-hosting.md](docs/self-hosting.md), and every variable is documented in
[docs/configuration.md](docs/configuration.md).

### Configuration

A handful of high-level keys cover most deployments; each expands into a preset that any
fine-grained variable can override:

| Variable | Values | Default |
| --- | --- | --- |
| `PITAYA_DEPLOYMENT` | `single` (one process, in-memory bus, migrations on boot) or `cluster` (replicas through PostgreSQL) | `single` |
| `PITAYA_PROXY` | `none`, `render`, `cloudflare`, `hops:N` | `none` |
| `PITAYA_PROTECTION` | `off`, `standard`, `strict` | `standard` |
| `PITAYA_FEATURES` | `collab,avatars,guests,public_links,agents` | `collab,avatars,guests,public_links,agents` |

See [docs/configuration.md](docs/configuration.md) for the protection presets and the full list.

### Features

Optional features are listed in `PITAYA_FEATURES`; anything not listed is off. A disabled feature
has its routes answer `404 {"code":"feature_disabled"}` and its background jobs are never started.
Clients read the active set from `GET /meta/v1/capabilities`.

| Feature | Variable | Default | Effect when off |
| --- | --- | --- | --- |
| Live collaboration | `PITAYA_FEATURES` contains `collab` | on | Collab, presence and ticket routes are disabled |
| Avatars | `PITAYA_FEATURES` contains `avatars` | on | Avatar routes are disabled and `avatar_url` is empty |
| Guests | `PITAYA_FEATURES` contains `guests` | on | Guest invites and the `guest` role are disabled (groups and path access stay on) |
| Public note links | `PITAYA_FEATURES` contains `public_links` | on | Share routes, the `/s/{id}` viewer and `/share/v1/{id}` are disabled |
| Telemetry | `OTEL_EXPORTER_OTLP_ENDPOINT` is set | off | No traces or metrics are exported |
| Tenancy | `PITAYA_TENANCY_MODE` | `single` | `multi` enables per-vault storage quotas, per-account caps and bills sync by the vault owner |
| Vault creation | `PITAYA_VAULT_CREATION` | `everyone` | `admins` lets only the instance admin (first user) create vaults |
| Email | `PITAYA_MAIL_DRIVER` | `none` | No verification, password reset or email-addressed invites; invite links still work |
| Email verification | `PITAYA_FEATURE_EMAIL_VERIFICATION` | `auto` | Verification routes and the code before sign-up are disabled; `auto` follows the mail driver |
| Password reset | `PITAYA_FEATURE_PASSWORD_RESET` | `auto` | No reset by email; `pitaya-sync reset-link <email>` still prints a link. `auto` follows the mail driver |
| Subscriptions | `PITAYA_SUBSCRIPTION_ENABLED` | `false` | No billing checks |
| Registration | `PITAYA_AUTH_REGISTRATION_MODE` | `open` | `first-user` or `closed` restrict sign-up |

`PITAYA_FEATURES=` (empty) turns every optional feature off.

Setting `PITAYA_FEATURE_EMAIL_VERIFICATION=true` or `PITAYA_FEATURE_PASSWORD_RESET=true` with
`PITAYA_MAIL_DRIVER=none` fails at startup instead of silently degrading.

### Email

Password reset emails lead with a short code and link to a page of the server that chooses the new
password. The browser derives the keys, so the server never sees the password (see the key model in
[docs/api.md](docs/api.md#key-model)). Without email, `pitaya-sync reset-link <email>` prints such a
link to the terminal, for one use within an hour.

With email on, a new account needs a code sent to its address first. That email is sent while the person
waits, so a failure is told on the page; it does not go through the outbox.

The other account emails (email change, password reset, verification of older accounts) and vault invites are written to the
`email_outbox` table in the same transaction as the action. After the commit a dispatcher claims
the row, sends it outside the transaction and records the result. Failed sends are retried after
1m, 5m, 30m, 2h and 6h; after 6 attempts (or a permanent rejection) the row is marked failed. A
sweep on boot and every hour picks up anything left behind, sent rows are deleted after 7 days and
failed rows after 30.

Drivers:

- `none` (default) disables email. Email verification and password reset by email are off, email changes
  apply immediately with the password, and invites only work through their link
  (`GET /vaults/v1/invites` returns an empty list).
- `log` prints messages to the server log, which is handy in development.
- `resend` sends through the [Resend](https://resend.com) API with an idempotency key per outbox
  row. Use it on hosts that block SMTP ports.
- `smtp` sends through any SMTP server.

```bash
PITAYA_SERVER_PUBLIC_URL=https://sync.example.com
PITAYA_MAIL_DRIVER=resend
PITAYA_MAIL_RESEND_API_KEY=re_...
PITAYA_MAIL_FROM="Pitaya <no-reply@example.com>"

# or
PITAYA_MAIL_DRIVER=smtp
PITAYA_MAIL_HOST=smtp.example.com
PITAYA_MAIL_PORT=587
PITAYA_MAIL_USERNAME=...
PITAYA_MAIL_PASSWORD=...
PITAYA_MAIL_FROM="Pitaya <no-reply@example.com>"
```

With mail enabled, email-addressed invites (listing and accepting by `invite_id`) and vaults with
`allowed_email_domains` require a verified email address (`403 email_not_verified`).

### Running several instances

Set `PITAYA_DEPLOYMENT=cluster` and any number of replicas can run behind a load balancer without
sticky sessions. Events, presence, collaboration relay, revocations and background jobs coordinate
through PostgreSQL. Run `pitaya-sync migrate up` before rolling out a new version, and set
`PITAYA_SERVER_DRAIN_DELAY` (for example `5s`) so the load balancer sees `/ready` fail before
streams are closed during a rolling deploy.

To try it locally with two replicas and Mailpit:

```bash
PITAYA_MAIL_DRIVER=smtp PITAYA_MAIL_HOST=mailpit PITAYA_MAIL_PORT=1025 PITAYA_MAIL_TLS_MODE=none \
  docker compose --profile replicas up -d
```

The replicas listen on `:8080` and `:8081`; captured emails are at `http://localhost:8025`.

## Releasing

Only a release publishes the image and updates production. Pull requests and `main` run the checks.

1. Run the `Release` workflow from `main` with the version, such as `0.2.0`. Pushing the tag `v0.2.0`
   of a commit on `main` does the same. The version must be newer than every other tag.
2. The workflow runs the checks, publishes `ghcr.io/pitaya-md/sync`, and creates the tag and the GitHub
   release, with notes from the titles of the pull requests.
3. A stable version without migrations goes to production by itself. After one with migrations, back up
   the database, then run the `Deploy` workflow with the version. Until then, do not release another
   version, because it would carry those migrations to production.

A test version, such as `0.2.0-rc.1`, never becomes `latest` and never goes to production by itself.

`Deploy` also puts an earlier version back, when both have the same migrations. Otherwise, release a
fix (see [Updating](docs/self-hosting.md#updating)). It moves the tag `production` of the image to the
version, then calls the Render deploy hook in the secret `RENDER_DEPLOY_HOOK_URL`. The source of that
service is `ghcr.io/pitaya-md/sync:production`, never `latest`: Render also deploys when a variable
changes, and `latest` would then bring a new version, with its migrations, without a backup.

## License

The sync server is licensed under the [GNU Affero General Public License v3.0 or later](LICENSE).
The name and the logo of Pitaya are not part of the license.
