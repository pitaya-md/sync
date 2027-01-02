# Self-hosting Pitaya Sync

This guide covers three paths:

1. [Docker Compose](#docker-compose): the whole server on one computer of yours. Start here.
2. [Render + Neon + R2 + Resend](#render--neon--r2--resend): the reference deployment, defined
   by [`render.yaml`](../render.yaml) and [`.env.example`](../.env.example).
3. [Generic Docker](#generic-docker): the same image with your own PostgreSQL and storage, or a cluster.

Every variable mentioned here is described in [configuration.md](configuration.md).

## Docker Compose

`pitaya-sync init` writes a folder with the whole server: `compose.yml`, `.env` with new secrets,
`backup.sh` and `restore.sh`. It runs the server and PostgreSQL 16, keeps the files in a volume and, with an
`https://` address, adds Caddy, which gets and renews the certificate.

```bash
mkdir pitaya && cd pitaya
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work" -w /work \
  ghcr.io/pitaya-md/sync:latest init --public-url https://sync.example.com
docker compose up -d
docker compose exec sync pitaya-sync doctor
```

The [guide for people](https://docs.pitaya.software/sync/self-hosting) explains each step, also the first
account, other people, updates and a restore on another computer. In short:

| Task | Command |
|------|---------|
| Back up, with the server on | `docker compose run --rm backup` |
| Update | `docker compose run --rm backup && docker compose pull && docker compose up -d` |
| Restore | `docker compose stop sync`, `docker compose run --rm restore <file>`, `docker compose up -d` |
| Write `compose.yml` and the scripts again, and keep `.env` | `init --update` |

What `init` does with each address:

| Address | HTTPS | The server answers at |
|---------|-------|-----------------------|
| `https://sync.example.com` | Caddy, on the ports 80 and 443 | only through Caddy |
| `https://...` with `--behind-proxy` | your proxy, which must send `X-Forwarded-For` | `127.0.0.1:8080` |
| `http://192.168.1.10:8080` | none, only for a network that you trust | that port, on every interface |

- Every variable of [configuration.md](configuration.md) works in `.env`. Run `docker compose up -d` after a
  change. Put a value with `$` in single quotes, because Compose reads `$name` as a variable.
- `PITAYA_IMAGE_TAG` chooses the version. `latest` changes only when you run `docker compose pull`.
- **Keep a copy of `.env` outside the server.** `PITAYA_VAULT_KEY_SECRET` wraps the keys of Standard
  (`managed`) vaults. Without it, those vaults no longer open. Do not change it after the first vault exists.
  `init` refuses to replace an `.env` unless you pass `--force`; never do that on a server in use.
- A backup holds `.env` too, so whoever has it can read Standard vaults. The file has mode 600. Copy it to
  another computer. The command fails when the database names a file that is not in the backup.
- `restore` changes nothing until the whole backup was read. If it stops after that, run it again with the
  same file before you start the server.

### Moving from the older stack

Before, the server came from [`deploy/compose/docker-compose.yml`](../deploy/compose/docker-compose.yml), with
SeaweedFS for the files. That stack goes on working and gets new versions, so there is no need to move. Its
commands are the same, with the name of the file:

```bash
docker compose -f deploy/compose/docker-compose.yml --env-file .env pull
docker compose -f deploy/compose/docker-compose.yml --env-file .env up -d
```

To move, run these steps in the folder of the clone, where the old `.env` is. The old volumes do not change.

```bash
old=$PWD
mkdir -p ../pitaya/backups/old/files && cd ../pitaya
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work" -w /work \
  ghcr.io/pitaya-md/sync:latest init --public-url <the same address>
for name in PITAYA_VAULT_KEY_SECRET PITAYA_AUTH_ACCESS_TOKEN_SECRET; do
  sed -i "s/^$name=.*/$(grep "^$name=" "$old/.env")/" .env
done

stack="docker compose -f $old/deploy/compose/docker-compose.yml --env-file $old/.env"
$stack stop sync
$stack exec -T postgres pg_dump -U pitaya -Fc pitaya_sync > backups/old/database.dump
docker run --rm --user "$(id -u):$(id -g)" --network compose_default -v "$PWD/backups/old/files:/files" \
  -e RCLONE_CONFIG_S3_TYPE=s3 -e RCLONE_CONFIG_S3_PROVIDER=SeaweedFS \
  -e RCLONE_CONFIG_S3_ENDPOINT=http://s3:8333 \
  -e RCLONE_CONFIG_S3_ACCESS_KEY_ID="$(sed -n 's/^PITAYA_STORAGE_ACCESS_KEY=//p' "$old/.env")" \
  -e RCLONE_CONFIG_S3_SECRET_ACCESS_KEY="$(sed -n 's/^PITAYA_STORAGE_SECRET_KEY=//p' "$old/.env")" \
  rclone/rclone:1.69 copy s3:pitaya-snapshots /files
cp .env backups/old/
tar -cf backups/old.tar -C backups/old .env database.dump files
$stack down
docker compose run --rm restore old.tar
docker compose up -d
```

Copy the other settings that you changed in the old `.env`. Then run `pitaya-sync doctor` and open your
vaults before you delete `backups/old`, `backups/old.tar` and the old volumes. The devices go on without a
new sign-in.

### Moving the data of an older Compose file

This is about `deploy/compose/docker-compose.yml`. The first version of that file mounted `pgdata` at `/var/lib/postgresql`. The image of PostgreSQL 16 keeps
its data in `/var/lib/postgresql/data`, so the database went to an anonymous volume, and `down` followed by
`up` started with an empty one. The data is still in the anonymous volume. Until you move it, do not run
`down` or `docker volume prune`.

See which one you have, before you update the file:

```bash
pg=$(docker compose -f deploy/compose/docker-compose.yml --env-file .env ps -aq postgres)
docker inspect -f '{{range .Mounts}}{{println .Name .Destination}}{{end}}' "$pg"
```

If `pgdata` is at `/var/lib/postgresql/data`, there is nothing to do. If a volume with a long name is there,
stop the server and copy that volume to `pgdata`:

```bash
old=<the volume with the long name>
new=<the volume that ends in pgdata>
docker compose -f deploy/compose/docker-compose.yml --env-file .env stop
docker run --rm -v "$old":/old:ro -v "$new":/new postgres:16-alpine \
  sh -c 'rmdir /new/data && cp -a /old/. /new/'
```

Then update the file, keep the `PITAYA_VAULT_KEY_SECRET` that the server already used in `.env`, and run
`up -d`. Check your vaults before you delete the old volume, which the copy does not change.

If you update the file first, PostgreSQL stops with `directory "/var/lib/postgresql/data" exists but is not
empty` and changes nothing. In that case, or if you already ran `down`, look for the old database among the
volumes that no container uses, then follow the steps above with its name:

```bash
for volume in $(docker volume ls -qf dangling=true); do
  docker run --rm -v "$volume":/v:ro postgres:16-alpine \
    sh -c 'test -f /v/PG_VERSION && ls -ld --full-time /v/pg_wal' && echo "$volume"
done
```

Each name printed is a database, with the date of its last writes above it. Each `down` and `up` left one
behind, so compare the dates and use the one from the time that you want back as `old`.

## Render + Neon + R2 + Resend

One Render web service (the released image, `PITAYA_DEPLOYMENT=single`) runs the server, Neon hosts
PostgreSQL, Cloudflare R2 stores the encrypted snapshots and Resend delivers email.

### 1. Create R2 storage

Create one private R2 bucket for snapshots, then create an R2 API token with Object Read & Write
permission scoped to that bucket. Note the S3 API endpoint from Cloudflare:

```text
https://<account-id>.r2.cloudflarestorage.com
```

The server never creates remote buckets, so the bucket must exist before the first deploy. The
Blueprint names it `pitaya-snapshots`; change `PITAYA_STORAGE_BUCKET` if yours differs.

### 2. Create the Neon database

Create a Neon project in the AWS region closest to the Render region. `render.yaml` uses
`virginia`, which pairs with Neon's `us-east-1`; every request makes several database round trips,
so keep both in the same region.

Copy the **direct** connection string, the one whose host does not contain `-pooler`, and keep
`sslmode=require`:

```env
PITAYA_DATABASE_URL=postgresql://<user>:<password>@<endpoint>.<region>.aws.neon.tech/<db>?sslmode=require
```

Do not use the pooled endpoint. Migrations hold a session-level advisory lock, which a
transaction-mode pooler does not preserve, and the server already keeps its own small pool
(5 connections in `single` mode).

Neon provides point-in-time restore, so no separate backup job is needed for this setup.

### 3. Set up Resend

Render's free plan blocks outbound SMTP ports, so use the `resend` mail driver. In Resend, verify
the domain you send from and create an API key with sending access. `PITAYA_MAIL_FROM` must use the
verified domain, for example `Pitaya <no-reply@example.com>`.

Each outbox row is sent with its own `Idempotency-Key`, so a retried request is not delivered
twice. If you do not want email at all, set `PITAYA_MAIL_DRIVER=none`: the code that confirms
an email before the account is created, password reset by email and email-addressed invites are then
off, and invites only work through their
link. For a forgotten password, run `pitaya-sync reset-link <email>` and hand the link to the person.

### 4. Create the Render service

In Render, create a new Blueprint and point it at your fork of this repository. Render reads
`render.yaml` and creates the `pitaya-sync` web service. Fill in the values marked `sync: false`
when prompted:

| Variable | Value |
|----------|-------|
| `PITAYA_SERVER_PUBLIC_URL` | `https://<your-service>.onrender.com` or your custom domain |
| `PITAYA_DATABASE_URL` | Neon direct connection string |
| `PITAYA_STORAGE_ENDPOINT` | `https://<account-id>.r2.cloudflarestorage.com` |
| `PITAYA_STORAGE_ACCESS_KEY` / `PITAYA_STORAGE_SECRET_KEY` | R2 token credentials |
| `PITAYA_MAIL_RESEND_API_KEY` | Resend API key |
| Stripe and Discord values | Leave empty unless you enable them |

`PITAYA_AUTH_ACCESS_TOKEN_SECRET` is generated by Render. Review the values the Blueprint sets
explicitly before the first deploy, because they describe Pitaya Cloud:

- `PITAYA_MAIL_FROM` and `PITAYA_CORS_ALLOWED_ORIGINS` point at `pitaya.software`; change them to
  your domain (desktop and mobile clients do not need CORS).
- `PITAYA_AUTH_REGISTRATION_MODE=open`; use `first-user` for a private server.
- `PITAYA_TENANCY_MODE=multi` with a `1GiB` default vault quota and per-account caps; use `single`
  if you do not need quotas.
- `PITAYA_FEATURES=collab,avatars,guests,public_links,agents`; drop what you do not want.
- `PITAYA_PROXY=render` and `PITAYA_PROTECTION=standard`.

The service listens on port `10000` (`PITAYA_SERVER_PORT`) and uses `/ready` as its health check. It
runs `ghcr.io/pitaya-md/sync:latest`, the newest stable version, but Render reads the tag only when it
deploys: choose Manual Deploy to update. Migrations run on boot because the deployment mode is
`single`, so read the release notes and back up the database first (see [Updating](#updating)).

### 5. Verify the client IP setting

Rate limits and the login lockout key on the client IP, so confirm that `PITAYA_PROXY=render`
resolves your real address after the first deploy. Failed requests are logged with `client_ip`;
request a route that does not exist and compare it with your public address:

```bash
curl -s https://<your-service>.onrender.com/does-not-exist
curl -s https://api.ipify.org
```

The `request failed` log line in the Render dashboard should show the address returned by the
second command. If it shows a private Render address, the proxy mode is wrong. If the log contains
`requests carry X-Forwarded-For but PITAYA_PROXY=none`, the variable is missing.

Also check the `configuration` line logged on boot and any warnings above it.

### 6. Know the free plan limits

- The service sleeps after about 15 minutes without traffic. The next request waits for a cold
  start of roughly a minute, and background jobs (cleanup, mail sweeps) only run while it is awake.
- The free plan runs exactly one instance, so it cannot scale horizontally. Keep
  `PITAYA_DEPLOYMENT=single`.
- Outbound SMTP ports are blocked; use `resend`.

A paid plan removes the sleep. To run several instances, switch to `PITAYA_DEPLOYMENT=cluster` and
run `pitaya-sync migrate up` before each rollout (see
[Multiple replicas behind Cloudflare](#multiple-replicas-behind-cloudflare)).

### 7. Configure Pitaya Desktop

Open Settings > Self-hosted sync in Pitaya and set the Sync URL to your public URL, for example:

```text
https://<your-service>.onrender.com
```

Then sign in or register against that server and link the vault.

## Generic Docker

Every [release](https://github.com/pitaya-md/sync/releases) publishes an image for amd64 and arm64 to
`ghcr.io/pitaya-md/sync`, with the tags `0.1.0`, `0.1` and `latest`. A test version, such as
`0.2.0-rc.1`, only gets its own tag. Commits on `main` publish nothing. Deploy an explicit version.

The image is distroless (`gcr.io/distroless/static-debian12:nonroot`): there is no shell and no
built-in `HEALTHCHECK`. Configure probes in your orchestrator or load balancer instead:

- `/health` for liveness (the process is up).
- `/ready` for readiness (database and storage reachable, `503` while draining).

The binary has a `migrate` subcommand: `pitaya-sync migrate up`, `migrate down N` and
`migrate version`. `pitaya-sync doctor` checks config, database, migrations, storage, public URL
and mail. `pitaya-sync vault-check <vault-id> [--json]` checks that a vault exists, that every
`file_latest` row has a current snapshot consistent with `latest_snapshot_version` and
`current_version`, and that the current snapshot blob exists in object storage. It does not
download file contents and does not check historical snapshot blobs. Output uses the same
`ok` / `warn` / `fail` lines as `doctor`. Exit `1` on failure, `2` on usage error.

Migration `000014` is a no-op (`SELECT 1`) so databases that have not applied the earlier
destructive vault-password change keep identity columns and `vault_keys`. Migration `000015`
restores those objects with `IF NOT EXISTS`. `migrate down 1` from `000015` is also a no-op, so a
rollback does not drop keys. If the original destructive `000014` already ran, wrapped vault keys
and identity columns return only from backup. Do not run these migrations against a database that
still holds real vaults until that backup exists.

You need PostgreSQL 16 and S3-compatible storage (R2, S3, MinIO, SeaweedFS). With
`PITAYA_STORAGE_BACKEND=s3` the bucket must exist beforehand; an `http://` endpoint disables TLS.

### Home or private network

One process on a trusted network, no reverse proxy, no email and no quotas:

```env
PITAYA_SERVER_ENV=production
PITAYA_SERVER_PUBLIC_URL=http://192.168.1.10:8080

PITAYA_DEPLOYMENT=single
PITAYA_PROXY=none
PITAYA_PROTECTION=off
PITAYA_TENANCY_MODE=single
PITAYA_MAIL_DRIVER=none
PITAYA_AUTH_REGISTRATION_MODE=first-user

PITAYA_DATABASE_URL=postgres://pitaya:<password>@postgres:5432/pitaya_sync?sslmode=disable
PITAYA_AUTH_ACCESS_TOKEN_SECRET=<openssl rand -hex 32>
PITAYA_VAULT_KEY_SECRET=<openssl rand -hex 32, keep a copy>

PITAYA_STORAGE_BACKEND=s3
PITAYA_STORAGE_ENDPOINT=http://minio:9000
PITAYA_STORAGE_ACCESS_KEY=<key>
PITAYA_STORAGE_SECRET_KEY=<secret>
PITAYA_STORAGE_BUCKET=pitaya-snapshots
```

```bash
docker run -d --name pitaya-sync --restart unless-stopped \
  --env-file .env -p 8080:8080 ghcr.io/pitaya-md/sync:0.1.0
```

Migrations run on boot. With `PITAYA_MAIL_DRIVER=none`, share invites by sending the
`invite_url` returned when you create them. `PITAYA_PROTECTION=off` disables rate limits and
connection caps; switch to `standard` if the server is reachable from the internet.

### Multiple replicas behind Cloudflare

Several replicas behind a load balancer, with Cloudflare in front and SMTP for email:

```env
PITAYA_SERVER_ENV=production
PITAYA_SERVER_PUBLIC_URL=https://sync.example.com
PITAYA_SERVER_DRAIN_DELAY=5s

PITAYA_DEPLOYMENT=cluster
PITAYA_PROXY=cloudflare
PITAYA_PROTECTION=standard
PITAYA_AUTH_REGISTRATION_MODE=open

PITAYA_DATABASE_URL=postgres://pitaya:<password>@db.internal:5432/pitaya_sync?sslmode=require
PITAYA_AUTH_ACCESS_TOKEN_SECRET=<openssl rand -hex 32, shared by every replica>
PITAYA_VAULT_KEY_SECRET=<openssl rand -hex 32, shared by every replica, keep a copy>

PITAYA_MAIL_DRIVER=smtp
PITAYA_MAIL_HOST=smtp.example.com
PITAYA_MAIL_PORT=587
PITAYA_MAIL_USERNAME=<user>
PITAYA_MAIL_PASSWORD=<password>
PITAYA_MAIL_FROM=Pitaya <no-reply@example.com>

PITAYA_STORAGE_BACKEND=r2
PITAYA_STORAGE_ENDPOINT=https://<account-id>.r2.cloudflarestorage.com
PITAYA_STORAGE_ACCESS_KEY=<key>
PITAYA_STORAGE_SECRET_KEY=<secret>
PITAYA_STORAGE_BUCKET=pitaya-snapshots
```

In `cluster` mode the replicas coordinate through PostgreSQL `LISTEN/NOTIFY`, so no sticky
sessions are needed, and migrations do not run on boot. Roll out a new version like this:

```bash
docker run --rm --env-file .env ghcr.io/pitaya-md/sync:0.2.0 migrate up
```

Then replace the replicas one at a time, waiting for each new one to report `/ready` before
stopping the next old one. `PITAYA_SERVER_DRAIN_DELAY` keeps `/ready` at `503` for that long before
SSE and collab streams are closed, so the load balancer stops routing first.

Things to check:

- `PITAYA_PROXY=cloudflare` trusts `CF-Connecting-IP`. Only use it when the origin is reachable
  exclusively through Cloudflare (a tunnel, or a firewall that allows only Cloudflare addresses).
  Behind a plain reverse proxy, use `hops:N` with the number of proxies instead.
- Each replica opens up to 10 database connections by default (`PITAYA_DATABASE_MAX_CONNS`) plus
  one `LISTEN` connection. Size `max_connections` on PostgreSQL accordingly, and use a direct
  connection rather than a transaction-mode pooler.
- Concurrency and stream caps from `PITAYA_PROTECTION` are per replica.

### Updating

The release notes warn when a version changes the database, and name its migrations. When you skip
versions, read the notes of each one.

1. If the database changes, back it up.
2. Deploy the new version. In `cluster` mode, run its `migrate up` first.
3. Check `/ready`, and `version` in `/meta/v1/capabilities`.

To go back to a version with the same migrations, deploy its number again. An earlier version does not
start on a database that a later one changed (`no migration found for version`). In that case, wait for
a version with the fix. Restoring the backup is the last resort, because it loses what was synced since.
Do not run `migrate down` on a server in use: it can delete data.

### Backups

The [Docker Compose](#docker-compose) install has its own command. For self-managed PostgreSQL, run `pg_dump -Fc` before upgrades and on a schedule, copy the dumps
off the host, and test a restore with `pg_restore` now and then. Snapshot blobs live in object
storage, but the database holds users, devices, vault membership, keys, sync events and the object
keys, so database backups are required for disaster recovery. Keep `PITAYA_VAULT_KEY_SECRET` with them, in a
safe place: a restored database cannot open Standard vaults without it.

## Sign-in page

`GET /sign-in` lets the app sign in through the browser. The page turns the password into a key on the
person's computer and sends only the key. The page itself comes from your server, so whoever controls
the server could change it and read passwords typed there. Signing in inside the app does not have that
risk and stays available.

Serve the page over HTTPS outside a private network. Behind a proxy, do not replace its
`Content-Security-Policy`, and do not log the query string of `/sign-in`.

## Maintenance

- Rotate `PITAYA_AUTH_ACCESS_TOKEN_SECRET` only with a planned sign-out window; existing access
  tokens become invalid.
- Rotate R2 or S3 keys by adding a new key in the storage provider, updating the environment,
  deploying, then revoking the old key.
- Create the first account immediately after publishing a new server, in the app or at
  `<PITAYA_SERVER_PUBLIC_URL>/account`.
  `GET /meta/v1/capabilities` reports `features.first_account: true` while the
  `users` table is empty, which is enough for anyone to see that the instance
  still has no owner.
- Keep `PITAYA_AUTH_REGISTRATION_MODE=first-user` for private servers after the first account is
  created, or switch it to `closed` when all expected users are invited.
- Keep `PITAYA_CORS_ALLOW_CREDENTIALS=false` unless you need cookie credentials. Bearer-token
  desktop clients do not require browser credential mode.
- Leave `OTEL_EXPORTER_OTLP_ENDPOINT` unset unless this instance should export traces and metrics
  to a collector or backend you operate. Logs stay on stderr either way.
- Subscriptions stay disabled (`PITAYA_SUBSCRIPTION_ENABLED=false`) for normal self-hosting. When
  enabled, production startup requires the Stripe secret key, price ID and webhook secret, and
  `PITAYA_SERVER_SITE_URL`, where people return after a payment. Checkout takes only cards, because
  Stripe activates a subscription before a slower method, such as boleto, is paid. Accounts start on the Free plan and can sync within that plan's ceilings. Dragon raises those ceilings.
- `PITAYA_DEVOPS_DISCORD_WEBHOOK_URL` sends account, device reuse, checkout and subscription
  events to Discord. Messages include user IDs, email addresses and billing metadata, so use a
  private channel and rotate the webhook if it is exposed. Delivery failures are logged and never
  block user-facing flows.
- Check the `configuration` log line and warnings after every upgrade.
- Removing a device revokes its refresh tokens. That device's next refresh
  returns `403 device_revoked`, which the app uses to show that this computer
  left the account.
- Password reset emails lead with a short code. The code is valid for 15 minutes
  and is exchanged at `POST /account/v1/password/reset/code`. The email also
  links to a page of the server that chooses the new password, valid for 1 hour.
- `pitaya-sync reset-link <email>` prints the same kind of link to the terminal, for servers without
  email. It works once and for 1 hour, a new link ends the older one, and only its hash is stored.
  Whoever has the link can take the account over, so check who asked and send it in private. In the
  container image: `docker exec <container> pitaya-sync reset-link <email>`.
