# Pitaya Sync Server

Go HTTP sync backend for the Pitaya note-taking app. Handles multi-device sync, multi-user shared vaults, real-time SSE notifications, JWT auth with rotating refresh tokens, device identity management, and E2E encryption (server never sees plaintext).

## Quick Reference

```bash
make build        # Build binary to ./bin/pitaya-sync
make run          # Build + run
make test         # All tests with -race
make test-unit    # ./internal/... with -race
make test-e2e     # Multi-instance E2E suite (Docker: postgres, s3, mailpit)
make test-integration # Postgres repository tests (build tag integration, PITAYA_TEST_DATABASE_URL)
make browser-keys # Rebuild the key code that the pages run (needs the Go version of go.mod)
make sqlc         # Regenerate internal/platform/postgres/db from queries + migrations
make lint         # golangci-lint
make fmt          # gofmt + goimports
make docker-up    # PostgreSQL 16 + SeaweedFS S3 via docker-compose
make docker-down  # Stop containers
make docker-reset # Destroy volumes + restart
make migrate-up   # Run migrations
make migrate-down # Rollback one migration
pitaya-sync migrate up      # Run migrations in the container image
pitaya-sync migrate version # Print migration version
pitaya-sync reset-link <email> # Print a link that chooses a new password (1 hour, one use)
docker compose --profile replicas up -d  # Adds sync-replica (:8081) + Mailpit (:1025/:8025)
```

Local dev envs live in `.env.local`, copied from `.env.local.example`. The Makefile loads it by
default for `make run` and Docker targets; use `make ENV_FILE=.env.stripe docker-up` for alternate
credential sets. Direct Docker Compose usage should pass `--env-file .env.local`.

## Project Structure

```
sync/
  cmd/server/main.go          # Entry point: config.Load, `migrate` subcommand, server.Run
  internal/
    domain/                    # Entities, errors, RBAC (permission.go), path access scope (scope.go); no internal imports
    auth/                      # Register/login/refresh/logout, hasher (bcrypt + sha256 auth keys), JWT, login throttle
    account/                   # Profile, password, email change/verification, reset, avatar
    accountpage/               # Sessions of the browser account page (cookie, codes from the app, same-origin checks)
    device/                    # Device list/revoke/rename/sync cursor
    vault/                     # Vaults, members, groups + path access (access.go), invites, keys, managed keys
    team/                      # Teams, team membership, team invites, explicit vault assignment
    file/                      # service.go (deps), upload.go, download.go, mutate.go (delete/rename/restore),
                               # query.go (info/list/history/changes), storage.go (quota), http.go, batch_http.go
    realtime/                  # SSE broker + handler; collab: collab_http.go (connect), collab_session.go,
                               # collab_cluster.go (cross-instance relay), collab_presence_http.go,
                               # collab_ticket_http.go, collab_frames.go; room broker, tickets
    deletion/                  # Account deletion: plan (what goes, what needs a new owner), decisions, one transaction
    profile/                   # GitHub connection and public profile (optional, needs a GitHub App)
    share/                     # E2E public note links: service, HTTP, /s/{id} viewer (embedded assets)
    subscription/              # Optional Stripe billing, Free/Dragon plans, usage
    devops/                    # Optional Discord notifications
    job/                       # Cleaner, blob janitor, mail dispatcher (mail_dispatcher.go)
    server/                    # Wiring (server.go), routes.go, protection.go (limiter wiring), blob_queue.go
                               # (after-commit kicks), overviews, readiness, background jobs
    platform/
      config/                  # Env-only config (caarlos0/env); profile.go expands high-level keys into presets,
                               # storage.go resolves S3 settings
      feature/                 # Feature set, feature.Require gate, /meta/v1/capabilities
      httpx/                   # JSON helpers, errors.go (domain error -> status/code table), auth + device middleware, claims
      authz/                   # Cached authorizer (role + compiled path access scope)
      bus/                     # Signal bus interface + in-memory impl, vault event helpers
      authkey/                 # Password to auth key, also built to WebAssembly for the sign-in page
      identity/                # Private key, password and recovery key of an account, only for the browser build
      lifecycle/               # Drain/stream tracking for graceful shutdown
      revocation/              # Immediate access-token revocation (per device/user), propagated through the bus
      txhook/                  # AfterCommit hooks run once the surrounding transaction commits
      pages/                   # HTML pages for email links, invite landing and browser sign-in
      secret/                  # Random tokens + hashes
      mail/                    # Email templates (embedded), SMTP, Resend and log mailers, permanent/retry errors
      avatar/                  # Avatar decoding, crop and JPEG re-encoding
      middleware/              # RequestID, SecurityHeaders, Logger, Recoverer, ClientIP, BodyLimit, keyed RateLimit
                               # (LRU), Concurrency
      postgres/                # Repositories, listener, signal bus, migrator; queries/*.sql -> db/ (sqlc)
      s3/                      # S3-compatible blob storage (minio-go)
      disk/                    # Blob storage in a folder, for self-hosting
      blobs/                   # Opens the storage that the config names
      fake/                    # In-memory repositories (tests + PITAYA_USE_FAKE_REPOS)
      validate/                # Input validation helpers
  migrations/                  # golang-migrate SQL files, one per entity (users … template_shares), embedded via migrations/embed.go
  test/e2e/                    # Multi-instance E2E suite (build tag e2e) + run.sh
  deploy/local/                # Local S3 credentials
  deploy/compose/              # Older self-hosted stack (SeaweedFS), kept for the servers that use it
  deploy/selfhost/             # Files that `pitaya-sync init` writes: compose.yml, backup.sh, restore.sh (embedded)
  docs/                        # api.md, configuration.md, self-hosting.md, sync-client-guide.md
  render.yaml                  # Render Blueprint (free plan, released image, /ready)
  .env.example                 # Reference env for Render (Neon + R2 + Resend) and self-hosting
  sqlc.yaml                    # sqlc config
  docker-compose.yml           # PostgreSQL 16 + SeaweedFS S3 (cluster mode); `replicas` profile adds sync-replica + Mailpit
  Dockerfile                   # Go builder + distroless static nonroot runtime (no shell, no HEALTHCHECK)
  Makefile                     # Build/test/sqlc/migrate/docker targets
```

## Architecture

Feature packages own their HTTP handlers (`http.go`, `*_http.go`), service (`service.go` or one
file per service) and the interfaces they consume (`ports.go`). Services are built from a `Deps`
struct (`NewService(Deps{...})`). Shared infrastructure lives under `platform/`.

- **domain/**: Pure Go structs, error sentinels and the permission matrix. No imports from other internal packages.
- **Feature packages** depend on `domain` and `platform/*` (plus `devops` for notifications) and
  do not import each other. Only `server/` wires them together and serves the cross-feature
  overviews.
- **platform/postgres**: implements the feature ports using sqlc-generated code in `postgres/db`.
- **server/**: `server.New` builds services from `config` + `feature.Set`; `routes.go` mounts
  handlers and wraps optional routes with `feature.Require` (`404 feature_disabled` when off).

## Code Conventions

- **No comments in code.** Code must be self-documenting via naming.
- **Agent access is vault-scoped.** The app creates an access with `POST /vaults/v1/{vaultID}/agents`. The agent exchanges `auth` at `POST /auth/v1/agent-token` for a 15 minute token with issuer `pitaya-agent`. That token reaches only what its creator reaches, inside the granted folders (or `all_folders`), never a path with a part that begins with a dot. Mode `read` writes Markdown only in the memory folder; `edit` also creates, changes, moves and deletes notes in the granted folders, always with a base version. `PATCH /vaults/v1/{vaultID}/agents/{agentID}` changes an access (creator only) and holds from the next request. Agent devices are hidden from device lists and cannot log in. `GET /vaults/v1/{vaultID}/agents/{agentID}/changes` (`agent/changes.go`) lists what an agent changed as runs of versions, so that the app can undo it; a run beside a version that is missing without a kept event is `unknown`, never a guess.
- **Billing is optional and backend-only.** Self-hosted deployments keep
  `PITAYA_SUBSCRIPTION_ENABLED=false`; Pitaya Cloud enables subscriptions. With subscriptions on,
  accounts without an active subscription use the Free plan (100 MiB, 3 owned vaults, 5 devices)
  and an active subscription uses Dragon (1 GiB, 5 owned vaults, 8 devices).
- All Go files use standard `gofmt` formatting.
- Error sentinels live in `domain/errors.go`. Handlers map domain errors to HTTP status codes.
- Request/response structs are defined in the package's handler files with json tags.
- SQL lives in `platform/postgres/queries/*.sql`; never hand-edit `platform/postgres/db/`.
- Binary data (encrypted keys, deltas) uses base64 encoding over JSON, raw binary over `application/octet-stream`.
- UUIDs are strings in JSON, `uuid.UUID` in Go.
- Timestamps are RFC3339 in JSON responses. Vault timestamps use `2006-01-02T15:04:05Z` layout; file timestamps use `time.RFC3339`.

## Branches, Commits, and Pull Requests

- Commit subjects and pull request titles follow
  [Conventional Commits](https://www.conventionalcommits.org/), in English: `feat(sync): ...`,
  `fix: ...`, `docs: ...`, `chore(deps): ...`.
- Branches use the same types: `<type>/<short-description>`, such as `fix/empty-search-results`. Never
  name one after a thread, a session, or an agent.
- Fill in every section of `.github/pull_request_template.md`.

## Auth Model

- JWT access token (15min, `Authorization: Bearer <token>`)
- Opaque refresh token (90 days, rotated on every use, reuse detection revokes entire token family)
- Device identity via `X-Device-ID` header (UUID, client-generated, required for all authenticated endpoints)
- Auth middleware extracts `AccessTokenClaims{UserID, Email}` into context
- Device middleware extracts `X-Device-ID` into context
- Access tokens carry the device id (`did` claim); `X-Device-ID` must match it or the request is rejected with `401 device_mismatch`
- A device id is owned by one user: logging in with a device id owned by another account returns `409 device_conflict`, and the client must generate a new device id
- Refresh loads the device before treating a revoked refresh token as reuse, so a removed device
  gets `403 device_revoked`. Refresh rotation runs in one transaction; reuse on an active device or a
  revoked device revokes the whole token family, except that a token presented again within 30s of
  its rotation (`refresh_tokens.rotated_at`), or later while nobody used the token that replaced it, gets a
  fresh pair. In the second case the unused replacement is revoked. A family without an active token, as after a
  sign-out or a password change, never comes back
- JWT validation pins HS256, the issuer, requires `exp` and `iat`, 30s leeway, millisecond precision
- Every change to a stored user goes through `UserRepository.Edit`, which locks the row and passes the current
  values to the change. A change that depends on a checked password compares the hash again inside `Edit`
- Access tokens are revoked immediately (`platform/revocation`, propagated through the bus) on
  logout, device revoke, password change (all devices except the current one) and reset; revoked
  tokens get `401 token_invalid`
- `kdf_version` 1 accounts store `sha256$` of the derived auth key (bcrypt hashes are rehashed on the
  next login); unknown emails compare against a dummy hash. Legacy passwords over 72 bytes are `400`.
  Bcrypt runs behind a semaphore (`503 server_busy` after 3s)
- `POST /auth/v1/authorize` (`auth/browser.go`) checks the password through the same `verifyCredentials` as
  login and stores only the hash of a code in `auth_codes`: 120 seconds, one use, PKCE `S256`, exact return
  addresses in `domain/auth_code.go`. `POST /auth/v1/token` locks the row and spends the code in the
  transaction that opens the session, so `device_conflict` and `limit_reached` keep it and a wrong proof
  spends it. A password change or reset deletes the pending codes before it revokes the refresh tokens
- With `email_verification` on, `POST /auth/v1/register` needs a code (`auth/registration_code.go`,
  `registration_codes`). `POST /auth/v1/register/code` answers the same for every address, with the same work:
  an address with an account reserves a row and gets another email. Keep it so, and check the code before
  looking for the account. Rows hold only HMACs. The email skips the outbox, because the person must know when
  it did not leave; `Release` then gives the send back. The registrations limit per IP sits on the code route
- Account page sessions (`accountpage/`, `account_sessions`) are a cookie that only `/account/web/*` reads.
  A session lasts one hour, or 30 days with `remember` (who came from the website). What hands out key material
  without asking for the password, such as `GET /account/web/me/keys`, needs `RequireRecentSession`: signed in less than
  an hour ago. A sign-in over a remembered session of the same account stays remembered.
  The website of `PITAYA_SERVER_SITE_URL` may use the routes behind `SameOriginOrSite`; whatever opens a session or
  touches the password, the email or the keys stays behind `SameOrigin`, because the website runs scripts of others.
  An address of the website that a request names goes through `domain.SiteURL.Owns`.
  The website also connects GitHub (`profile/`): GitHub returns to `{site}/account/github`, because the `Strict`
  cookie does not travel from github.com. `attempt.go` signs the `state` for the session that started and derives the
  PKCE verifier from it, so nothing is stored; the GitHub token is dropped after `GET /user`. `public_profiles`
  belongs to a row of `github_connections` and goes with it. A public answer never carries the account id, not even
  in the address of the picture, and a login that moved belongs to the newest connection.
  `POST /account/v1/page-link` gives an app a 60 second code (`account_page_links`, only the hash is stored)
  for `{server}/account#code=`. The rows are read on every request. A password change or reset and a sign-out
  of every device delete all of them, a device sign-out or removal those of that device: delete them after
  the refresh tokens are revoked, because a new code locks the refresh token of its device
- Login, and every password typed for an account change (`account.checkPassword`), is throttled per email + client IP (`429 too_many_attempts` + `Retry-After`, 1m doubling to 1h)
- Revoked devices are reactivated on successful login with valid credentials
- Client clears device_id from keychain on logout; a fresh UUID is generated on next login

## E2E Encryption

Server is "dumb encrypted storage." It stores encrypted blobs and encrypted keys. It never sees plaintext content.

- Per-user X25519 identity; the private key is wrapped client-side (Argon2id + HKDF, `kdf_version` 1)
  and the server only stores `kdf_salt`, `public_key`, `encrypted_private_key` and the recovery wrap.
  Clients send an HKDF-derived auth key as `password` (`POST /auth/v1/prelogin` returns the salt;
  unknown emails get a deterministic fake salt from HMAC(JWT secret)). Register accepts no salt
  (`kdf_version` 0), salt only (`kdf_version` 1, identity unset), or salt plus identity keys. Any
  other mix is `400`. `kdf_version` 0 is legacy.
- Vault master key sealed per-member to their X25519 public key (`vault_keys`, opaque); a changed
  identity drops the user's vault keys and emits `member_key_changed`
- Per-file ephemeral key encrypted with vault master key
- XChaCha20-Poly1305 for symmetric encryption
- All merge logic is client-side (three-way merge via diff-match-patch)

## Vault Roles (RBAC)

`owner` > `admin` > `editor` > `viewer` > `guest`

Permissions are a static bitmask matrix in `domain/permission.go` (`PermFileRead`, `PermFileWrite`,
`PermMemberRead`, `PermMemberManage`, `PermInviteManage`, `PermKeyGrant`, `PermVaultUpdate`,
`PermVaultDelete`). Services check access only through `platform/authz` (`Require`, `RequirePath`,
`Access`); never compare roles by hand.

- **owner**: everything, including deleting the vault and promoting admins
- **admin**: members, invites, key grants and vault settings; can only manage roles below its own
- **editor**: read + write files
- **viewer**: read-only (collab updates from viewers are dropped)
- **guest**: no access by default; only paths granted through access entries. Created only through
  guest invites (`grants` in the invite become `user` entries on accept). Gated by `guests` in
  `PITAYA_FEATURES`; guests lose access when the feature is off or the vault sets `allow_guests=false`.

### Groups and path access (always on)

- `vault_groups` / `vault_group_members`, `vault_path_rules` (path, `restricted`) and
  `vault_path_access` (principal `user|group`, level `view|edit`). Only admins/owners mutate them
  (`/vaults/v1/{id}/groups`, `GET/PUT /vaults/v1/{id}/access`).
- `domain.CompileScope` builds the effective `Scope` (All / Base level / Rules, deepest match):
  owner/admin `All`; base editor `edit`, viewer `view`, guest `none`; restricted rules use only
  their entries, others take max(entry, inherited). `RequirePath` decides file reads/writes by the
  scope, so a viewer with an `edit` entry can write there. The authorizer loads the member row plus
  one `ListUserRuleAccess` query (rules + the user's direct and group entries).
- Folder rule `A/` covers the prefix, file rule is exact. File rename moves exact-file rules and
  carries a folder rule to a new empty folder (`domain.FolderCarryCandidates`); delete removes the
  exact-file rule; both inside the file transaction (`file.Deps.Access`).
- List/changes/SSE replay prefilter in SQL when base is `none`, then filter in Go (`Scope.CanRead`).
- `authz.NewCached` caches access per vault/user for 30s. Every access mutation (groups, rules, role
  change, removal, guest accept) publishes a `vault_access` signal: every instance invalidates the
  whole vault and emits the `access_changed` SSE event; open SSE streams recompute their scope and
  collab sockets whose read/write access changed are closed (`4403`).
- A role change or removal also publishes the per-user `access` signal that disconnects the
  member's SSE and collab sockets on every instance.

## Tenancy

- `PITAYA_TENANCY_MODE=single` (default) or `multi`. Multi enables per-vault storage quotas
  (`storage_quota_bytes`, set by instance admins via `PATCH /vaults/v1/{id}`, `507 quota_exceeded`)
  and counts `/sync/v1/vaults/{id}/...` storage against the vault owner's plan ceiling.
- New vaults get `PITAYA_TENANCY_DEFAULT_VAULT_QUOTA` (multi default `1GiB`). Multi mode also caps
  vaults and devices per user, pending invites and shares per vault (`403 limit_reached`).
- Delta bytes are added to vault storage and released when a snapshot prunes them; a daily
  `vault_storage_reconcile` task corrects drift. `PATCH /vaults/v1/{id}` locks the vault row.
- The first registered user is the instance admin (`users.is_instance_admin`).
  `PITAYA_VAULT_CREATION=admins` limits vault creation to instance admins.
- Vault settings: `icon`, `allowed_email_domains` (checked on invite and accept), `allow_guests`.
- `POST /vaults/v1/` and `POST /vaults/v1/{id}/invites/` accept a client `id` for idempotent
  retries; replaying an invite rotates its token.

## File Sync Model

- **Snapshots**: Full encrypted file content stored in S3-compatible storage (SeaweedFS locally, R2/S3 in production). Versioned per file.
- **Deltas**: Small encrypted diffs (0.5-5KB) stored as BYTEA in PostgreSQL. Client computes deltas locally.
- **file_latest**: Tracks current version, checksum, size, content_type, deleted flag per file per vault. Also tracks `LatestSnapshotVersion` and `SizeBytes` for delta policy evaluation.
- **sync_events**: Append-only log of file mutations. Used for SSE replay and polling fallback.
- Upload: `POST /sync/v1/vaults/{vaultID}/files` with `application/octet-stream` body, metadata in `X-File-Path` (percent-encoded when `X-File-Path-Encoding: uri`), `X-Local-Hash` (or its alias `X-Checksum`), `X-Content-Type`, optional `X-Base-Version` headers. `Content-Length` is required (`411 length_required`). The blob is stored before the metadata transaction; `file_latest` rows are locked with `SELECT ... FOR UPDATE` on every mutation. An unchanged checksum returns `200` (new snapshots `201`). When the commit outcome is unknown (`domain.ErrCommitUncertain`) the blob is kept.
- Delta retry: resending an already applied delta from the same device returns the current info instead of `409`.
- Rename moves snapshots and deltas to the new path, so history and downloads follow the file. Paths are locked in sorted order; `postgres.Transactor` retries `40P01`/`40001` up to 3 times.
- Download: `GET /sync/v1/vaults/{vaultID}/files?path=...&version=...` returns raw binary with metadata in response headers (`X-File-Version`, `X-Snapshot-Version`, `X-Author-Device-ID`, ...). Latest of a deleted file is `404`; a historical download reports the served snapshot's version. `ETag` is the snapshot id (`If-None-Match` -> `304`), `Cache-Control` is `immutable` with `version` and `no-cache` for latest.
- Batch download: `POST /files/batch` streams `application/vnd.pitaya.batch` frames
  (`[u32 BE header len][JSON header][u64 BE body len][body]`), max 200 items / 64 MB, at most
  16 MiB read ahead and one concurrent batch per user.
- List: `GET /files/list` supports `limit` (default 1000, max 5000) / `cursor` (`X-Next-Cursor`),
  returns `X-Latest-Event-ID` and a weak `ETag` (first page) so `If-None-Match` gets `304`.
- Changes: `GET /changes` clamps `limit` to 1000 and sets `X-Has-More` / `X-Next-Cursor`. Event
  cleanup advances `sync_event_watermark.pruned_through`; a `since` below it returns
  `410 cursor_expired` (SSE sends a `reset` event instead).
- `PUT /sync/v1/vaults/{id}/cursor` stores a per-device, per-vault cursor (`device_vault_cursors`).
- Blobs are tracked in `blob_uploads_pending` until the metadata commits; deletions go through the
  `blob_deletions` queue. `job.BlobJanitor` deletes orphans and drains the queue with backoff.
- History cleanup (`internal/file/history_cleanup.go`, owner only): `GET /history/usage` and
  `POST /history/purge {before}`. A purged snapshot keeps its row with an empty `encrypted_blob_key` and
  size 0 (`FileSnapshot.Purged`), so versions have no gaps; a live file keeps its last full version up
  to `before` and all that follows, and a purged deleted file keeps its tombstone
  (`latest_snapshot_version = 0`). Code that reads a blob key must handle the empty one.
- **Delta-first sync**: Server signals `needs_snapshot: true` in UploadDelta response when client should create a new snapshot. Two triggers: max delta count (default 10) and accumulated delta size ratio vs last snapshot size (default 0.5). When a new snapshot is uploaded, old deltas (before snapshot version) are cleaned up automatically.

## Multi-instance

`PITAYA_DEPLOYMENT` picks the topology (`platform/config/profile.go`):

- `single` (default): one process. In-memory bus (`bus.NewMemory`), in-memory collab presence, no
  `LISTEN` connection, the file service publishes sync events straight to the SSE broker,
  migrations run on boot, pool 5/0 with 2m idle, background jobs run without the advisory locker.
- `cluster`: N stateless replicas; PostgreSQL is the source of truth and the message bus. Run
  `pitaya-sync migrate up` before rolling out; pool 10/1.

In `cluster` mode:

- One `LISTEN` connection per instance (`postgres.Listener`) handles `sync_events`,
  `pitaya_signals` and `subscription_updates`. On reconnect it catches up missed sync events
  (`SyncEventRelay.CatchUp`), invalidates the authorizer and rechecks access of open streams.
- `bus.Bus` (`postgres.SignalBus`) carries ephemeral vault events (`member_joined`,
  `key_granted`, `collab_active`...), access revocations and collab relay frames. Payloads above
  7KB go through the `realtime_relay` table and NOTIFY only carries the row id.
- Sync events lock the vault row (`FOR NO KEY UPDATE`) before inserting, so event ids are
  monotonic in commit order per vault and `Last-Event-ID` replay has no gaps.
- Background jobs (`job.Cleaner`, `job.BlobJanitor`, `job.MailDispatcher`) are safe on N replicas:
  cleaners take a transaction-scoped advisory lock, queue workers claim rows with
  `FOR UPDATE SKIP LOCKED`. The blob janitor and mail dispatcher are kicked after commit
  (`platform/txhook`, `server/blob_queue.go`); the janitor also sweeps every
  `PITAYA_JOBS_SWEEP_INTERVAL` (1h).
- Collab tickets are HMAC-signed, valid on any instance and single use per instance.
- Access-token revocations travel over the bus so every instance rejects them immediately.
- Shutdown drains: `/ready` returns 503, waits `PITAYA_SERVER_DRAIN_DELAY`, closes SSE/WebSocket
  streams (collab flushes buffered updates), then shuts down HTTP.

## Accounts and Email

- Account deletion (`deletion/`, `/account/web/me/deletion`) is one transaction. Stripe comes last in it, inside
  `subscription.Service.CloseAccount`, so an answer that does not come rolls everything back. Blobs go through
  `blob_deletions`. The `users` row stays blank, with `deleted_at`, because history points to it; queries that look
  for an account skip it. The refresh tokens that were valid stay, revoked, until they expire, so that a device
  learns `401 account_deleted`. Inside, never call a service that opens its own transaction. A new column that points to a
  person, or holds personal data, joins `queries/erasure.sql`: `TestDeletingAnAccount` looks at every table.
  Whatever gives a person a vault or a team skips deleted accounts and locks the row (`AddMember`, `AddTeamMember`).
  Only `SameOrigin` reaches these routes; the website links to `/account#delete`
- `/account/v1/me` profile (name, locale), password change (revokes other devices; kdf 1 accounts
  send the new salt, plus the re-wrapped private key when identity is stored), email change (confirmation sent to the new address,
  notice to the old one), email verification, forgot/reset password, avatar (re-encoded to a 256px
  JPEG, served immutable from `/avatars/v1/...`), identity keys (`GET/PUT /me/keys`, where
  `only_if_missing` answers `409 keys_exist` instead of replacing an identity, `GET/PUT /me/recovery`) and the legacy X25519 public key route.
- Password reset emails lead with a short Crockford code. `POST /account/v1/password/reset/code`
  exchanges that code for a normal reset token. The link of the email opens the account page at the
  new password. Page and app call `POST /account/v1/password/reset/prepare` (recovery wrap, token not
  consumed) and then reset with the new key material. `pitaya-sync reset-link <email>`
  (`Service.CreateResetLink`) makes the link without email; its token does not confirm the address, and
  prepare and reset therefore stay on when `password_reset` is off.
- Emails are written to `email_outbox` in the same transaction as the action; after commit the
  outbox id is pushed to `job.MailDispatcher`, which claims the row with a 2-minute lease and sends
  outside the transaction. Retries back off 1m/5m/30m/2h/6h (or the provider's `Retry-After`); after
  6 attempts or a permanent error (`mail.ErrPermanent`) the row is dead-lettered (`failed_at`). A
  boot sweep and the hourly cleaner (`email_outbox_sweep`) pick up missed rows; sent rows are deleted
  after 7 days and dead ones after 30. Drivers: `log`, `smtp`, `resend` (`mail/resend.go`, 2 req/s,
  `Idempotency-Key: pitaya-outbox-<id>`). Templates live in `platform/mail/templates/{en,pt-BR}`.
  Each template defines `subject` and `text` plus the HTML blocks `preheader`, `heading`, `body`,
  `note` and optionally `cta`, `details` and `why`; `layout.html` owns the card, the pill CTA (shown
  only when `Link` is set), the copyable fallback link, dark mode and the footer. The renderer adds
  `Locale` to the HTML data.
- `PITAYA_MAIL_DRIVER=none` (default) disables mail: invites still return `invite_url`, email
  change applies immediately (`200 {"status":"changed"}`), verification and the forgot and reset code routes
  return `404 feature_disabled`, and email-addressed invites are off (`GET /vaults/v1/invites`
  returns `[]`, accept by `invite_id` is `404 feature_disabled`). With mail on, email-addressed
  invites and vaults with `allowed_email_domains` require a verified email (`403 email_not_verified`);
  see `vault.EmailTrust` and `server.inviteEmailTrust`.
- Links in emails open GET pages that only render a form; the token is consumed on POST so email
  scanners cannot burn it. GET pages peek the token first, so an expired or used link shows the
  expired page.
- `platform/pages` renders every callback page from one `card` template (en/pt-BR by `Accept-Language`)
  with a strict CSP (no inline styles or scripts). Shared assets (`pitaya.css`, `logo.svg`, `logo.png`,
  `pages.js`) are embedded and served at `/assets/v1/*`; emails use `{PublicURL}/assets/v1/logo.png`.
- `pitaya.css` is the only place for colors, type, buttons and fields of every page. Its values are those
  of the desktop app (`crates/theme/src/builtin/{paper,ink}.rs` and `crates/onboarding/src/pieces.rs` in
  `pitaya-md/pitaya`), the fonts are those of the system and the icons are coolicons, as in the app. Emails
  repeat the same colors inline. Published notes bring styles that read `--callout-*`, `--tag-*`, `--text-*`,
  `--bg-secondary`, `--border-strong` and `--font-code`, so keep those names.
- `GET /sign-in` (`auth/sign_in_page.go`, `pages/sign_in.go`, `assets/sign-in/`) has its own template and
  CSP. The password never leaves the page: a worker derives the auth key with `platform/authkey`, the same Go
  code compiled to WebAssembly, because browsers have no Argon2 and `crypto.subtle` is missing over plain
  `http`. After a change in `authkey`, `identity`, `golang.org/x/crypto` or the Go version of `go.mod`, run
  `make browser-keys`; `TestBrowserBuildsMatchTheSource` compares the committed files with new builds.
- `platform/identity` repeats `crates/sync/src/crypto` of `pitaya-md/pitaya` for the account page: password
  change, recovery key, recovery and new identity. `testdata/keys.json` holds the vectors of the app. It runs
  in a worker (`assets/account/worker.js`); the server never calls it.
  `html/template` replaces a custom scheme in any `data-*` attribute whose name contains `uri`, `url` or `src`
- `GET /account` (`accountpage/`, `pages/account.go`, `assets/account/account.js`) shows no personal data in its
  HTML. `/account/web/*` puts the owner of the session in the same context as a token, so the handlers of
  `account`, `device` and `subscription` serve both. `assets/client.js` holds what it shares with `/sign-in`.
  Every tab shares the cookie, so a change must name the account on screen in `X-Account-ID`
  (`409 other_account`). `/account#register` opens the sign-up; `pages/register.go`, `templates/register.html`
  and `assets/register.js` are the one sign-up of `/account` and `/sign-in`, which stores a
  salt and no identity: the app creates the keys. A password change keeps the session that asked (`DeleteByUserExcept`)
- `assets/reset.js` and `templates/reset.html` are the forgotten password of `/account` and `/sign-in`, also
  opened by `/account#forgot` or `/account#forgot=<email>`. The
  recovery key opens the identity in the worker. Without it the person confirms again, then gets a new
  identity and recovery key, and the account loses its `e2e` vault keys.

## Sharing and Keys

- Invites carry a random token (only its hash is stored). The email links to `/invite/{token}`,
  a landing page that opens `pitaya://invite/{token}?server=` and preserves the URL fragment so the client
  can put an E2E secret there. A browser says nothing when no app takes the link, so the page then opens its
  help: install, copy the link, or `pitaya-preview://`, the scheme of the app's test builds. The page shows the vault, member count, role and expiry, and
  `POST /invite/{token}/decline` deletes the invite and emails the inviter (`invite_declined`).
  Replaying an invite `id` rotates the token and re-sends the email with the new link.
- `POST /vaults/v1/invites/accept` accepts `{token}` (any account) or `{invite_id}` (email match
  plus the email trust rules above). One pending invite per vault + email (unique index); pending
  lists exclude expired invites.
- `POST /vaults/v1/` requires `encryption_mode` (`e2e` or `managed`) and accepts optional `team_id`.
  The mode does not change later. `e2e` keeps per-member sealed keys in `vault_keys`. `managed`
  generates the VEK on the server, stores it wrapped with `PITAYA_VAULT_KEY_SECRET`, and returns the
  raw key from `GET /vaults/v1/{id}/keys/me`. Managed vaults reject `encrypted_vault_key`,
  `keys/pending` and manual grants.
- `encrypted_vault_key` is optional on `e2e` vault creation and invites. Members with an identity and no key appear in
  `GET /vaults/v1/{id}/keys/pending` with their public key, name, email and avatar; an admin seals
  the VEK to that key and calls `PUT /vaults/v1/{id}/keys/{userID}` (`key_granted`). Grants are
  insert-only (`409 key_exists`) unless the actor outranks the target.
- Teams live under `/teams/v1`. Joining a team does not open team vaults. Owner and admin assign a
  team member to a vault with `POST /teams/v1/{id}/vaults/{vaultID}/members` and change or remove them
  at `.../members/{userID}`, never the vault owner; an admin cannot touch the team owner or another
  admin. Accepting a team vault invite also adds the person to the team. Leaving a team removes the
  person from that team's vaults.
  Team invites link to `/team-invite/{token}`, a landing page that opens
  `pitaya://team-invite/{token}?server=` and can decline; `domain.EmailTrust` applies to accept and
  decline by `invite_id`, as in vault invites. `GET /team-invites/v1/{token}` is the public preview.
  An invite can carry vaults (`team_invite_vaults`), opened on accept while the inviter still manages the team.
  `PUT /teams/v1/{id}/image` stores a re-encoded JPEG; those bytes count toward the team owner's plan storage.

## Public Note Links

- `internal/share` owns `note_shares` (one row per vault path). The client encrypts a gzip JSON
  bundle with a random link key, uploads ciphertext, and keeps the key in the URL fragment; the
  server stores `wrapped_key` (link key wrapped with the VEK) so members can republish.
- Sharing needs `PermNoteShare` (owner, admin, editor) and the vault's `allow_public_links`.
  Turning the setting off makes existing links 404. File delete revokes the link and rename moves
  it inside the file transaction (`file.Deps.Shares`). Content counts toward vault storage and
  quota; old revisions and revoked links go through `blob_deletions`.
- `/s/{id}` serves a static viewer with `script-src 'self'` and `frame-ancestors 'none'`; decrypted
  HTML renders in an iframe sandboxed with `allow-same-origin` but never `allow-scripts`, so the
  page can size it and build the table of contents. The header shows the bundle's optional
  `author` and `tags`, the share `updated_at`, read time, a Paper/Ink toggle and copy link.

## Realtime Collaboration

- WebSocket `GET /sync/v1/vaults/{vaultID}/collab?path=&ticket=` (`github.com/coder/websocket`).
  JSON frames by default; `&frames=binary` sends `sync_step1/sync_step2/update/awareness` as binary
  (`collab_frames.go`): client→server `[opcode][payload]`, server→client
  `[opcode][client_id len][client_id][payload]`, opcodes 1–4. Control messages stay JSON; JSON and
  binary clients can share a room.
- Ticket (`POST /collab/tickets`) is HMAC-signed, valid 60s and single use (each instance remembers
  consumed signatures). Sockets per user are capped before the upgrade (`429 rate_limited`), and
  each socket has a message rate limit (close `4429`).
- On join the server sends `welcome` (`v: 1`, `client_id`, `up_to`, `peers`), then the compacted
  state (`sync_step2`), persisted updates, this instance's unflushed updates and finally `synced`.
  Pending (unflushed) updates are read before the document is loaded so none are lost to a
  concurrent flush. Outgoing buffer is 1024 frames or `PITAYA_COLLAB_MAX_BUF_BYTES` of unread
  payload, whichever fills first (`4408` when full).
- Payloads are always client-side encrypted (`[0x01][nonce][AES-GCM ct||tag]`, key
  `HKDF(VEK, "cortex/collab/v1")`); the server only relays and stores opaque bytes.
- Every relayed JSON frame carries a server-stamped `from` (user id, name, avatar, `can_write`);
  binary frames carry the sender's `client_id`, so awareness/cursors cannot be spoofed. `peer_joined` / `peer_left` announce presence.
- Frames are relayed to other instances only when the room has remote peers (tracked through the
  `collab_presence` table), so a single instance pays no bus cost.
- `compact` must send `up_to` (from `welcome`); it is capped at the session's welcome `up_to` and
  only updates with id <= `up_to` are deleted. `collab_documents.compacted_up_to` is locked during
  compaction and an older or equal `up_to` is ignored.
- Buffered updates flush every `PITAYA_COLLAB_FLUSH_INTERVAL` (2s), when a peer leaves and on shutdown.
- Rename moves the collab document with the file; delete removes it in the same transaction.

## SSE

- Endpoint: `GET /sync/v1/vaults/{vaultID}/events`
- Event types: `file_created`, `file_updated`, `file_deleted`, `file_renamed` (with id) and the
  ephemeral `collab_active`, `collab_inactive`, `member_joined`, `member_role_changed`,
  `member_removed`, `key_granted`, `member_key_changed`, `access_changed` (no id), plus `ping`
- `Last-Event-ID` header for replay on reconnect; a cursor below `sync_event_watermark` gets a
  `reset` event (`{"reason":"cursor_expired"}`) instead of the replay
- First frame is `retry: 5000`; 30s ping interval; every write has a 30s deadline
- Streams per user and per instance are capped (`503 server_busy` + `Retry-After`)
- Slow subscribers are disconnected when their buffer is full; clients reconnect with `Last-Event-ID`
- In `cluster` mode events reach the broker only through PostgreSQL `NOTIFY` (id only) + `GetByID`, so every instance emits the same payload exactly once; `single` and fake-repo mode publish directly
- The handler subscribes before replaying, and drops events already sent during replay
- Polling fallback: `GET /sync/v1/vaults/{vaultID}/changes?since=<event_id>`
- `GET /account/v1/events` (`realtime/account_sse_http.go`) is the per-account stream: `team_changed`,
  `teams_changed`, `invites_changed`, `reset`, `ping`, without ids or replay. A mutation of a team, its
  vaults or an invite must publish through `bus.PublishTeamChanged`, `PublishTeamsChanged` or
  `PublishInvitesChanged`; one `account` signal carries every recipient
- File events are filtered by the caller's scope; guests only get member/key events about themselves

## API docs

- OpenAPI 3.1 is generated from Huma v2 operations (`internal/apidocs.Generate`, chi adapter) and
  served at `/docs/openapi.yaml`; `/docs` is Swagger UI loaded from jsDelivr with a pinned version
  and SRI hashes under a strict CSP. Both are always mounted. There is no hand-written spec file.
- To add a route, keep the chi handler and register a Huma operation in that package's
  `RegisterOpenAPI` with the request/response structs. The generated spec picks up JSON field
  changes from those structs. Binary, SSE, WebSocket, HTML and webhook routes stay on their current
  handlers and are registered with explicit operation descriptions.
- `TestOpenAPISpecDocumentsEveryRoute` walks the real router and compares it with the generated spec.
- Each package has a `contract_test.go` (`apidocstest.AssertMatches`) that compares the JSON tags of
  its request/response structs with the matching generated `components.schemas` entry.

## Testing

```bash
make test             # go test ./... -race
make test-integration # go test -tags integration ./internal/platform/postgres/... (PITAYA_TEST_DATABASE_URL)
make test-e2e         # docker compose --profile replicas up postgres s3 mailpit, then test/e2e/run.sh
```

- Unit and service tests live next to the code and use `platform/fake` repositories.
- Router-level HTTP tests live in `internal/server/*_test.go` (`httptest.NewRecorder`, and
  `httptest.NewServer` for SSE/WebSocket). SSE tests use an `sseReader` (single goroutine owns the
  scanner); file tests use `doRawRequest` for binary uploads.
- Bcrypt cost 4 in tests (`auth.NewBcryptHasherWithCost(4)`).
- Integration (`internal/platform/postgres/integration_test.go`, build tag `integration`): runs the
  repositories against a real database from `PITAYA_TEST_DATABASE_URL` (e.g. event watermark).
- E2E (`test/e2e`, build tag `e2e`): `run.sh` migrates and starts 4 binaries against real
  PostgreSQL/S3 with `PITAYA_PROTECTION=off`. Three run `PITAYA_DEPLOYMENT=cluster`: two instances
  (:8080, :8081) with SMTP to Mailpit and a minimal multi-tenant instance (:8082) with
  `PITAYA_FEATURES=` and mail off. The full suite covers multi-instance SSE/collab, sync contracts,
  guest scope, groups/path access, prelogin/kdf/key upgrade/reset, orphaned uploads, the minimal
  feature set, quotas and graceful drain. A second stage runs a subset (sync contracts, guest scope,
  groups/path access, keys, note shares) against a `single`-mode instance (:8083). A third one runs the sync
  contracts and note shares on `disk` storage (:8084), after the others stop.
- CI (`.github/workflows/ci.yml`): `gofmt -l`, `go vet` (including `e2e` and `integration` tags),
  `go test -race`, govulncheck; the `e2e` job runs the E2E suite, the integration tests and a
  `migrate down 1` / `migrate up` round trip; the `image` job builds the image and publishes nothing.
- Only `release.yml` publishes the image, for a version (started by hand on `main`, or by a `v*` tag).
  `scripts/release-version.sh` refuses a version that is not newer than every tag. `deploy.yml` puts a
  released version in production, and only it moves the image tag `production`, which Render follows. A
  version with new migrations waits for a backup and a manual `Deploy`, because an earlier binary does
  not start on a newer database. See Releasing in `README.md`.

## Config

All config via environment variables with `PITAYA_` prefix (plus `PORT` when
`PITAYA_SERVER_PORT` is unset), parsed by `caarlos0/env` in `platform/config` (no config file).
`profile.go` expands the high-level keys into presets; any fine-grained variable set explicitly
wins over its preset. Invalid combinations fail at boot; boot logs a `configuration` summary and
the collected `cfg.Warnings`. The full list of fine-grained variables and the protection preset
numbers live in `docs/configuration.md`; keep it in sync when adding config.

| Variable | Default | Description |
|----------|---------|-------------|
| PITAYA_DEPLOYMENT | single | `single` (memory bus, migrations on boot, pool 5/0) or `cluster` (PG LISTEN/NOTIFY bus, run `migrate up` separately, pool 10/1) |
| PITAYA_PROXY | none | `none`, `render` (= `hops:1`), `cloudflare` (`CF-Connecting-IP`) or `hops:N` (Nth `X-Forwarded-For` hop from the right) |
| PITAYA_PROTECTION | standard | `off`, `standard`, `strict` presets for rate limits, body/file sizes, upload/stream/collab caps, login lockout (`protectionPresets`) |
| PITAYA_FEATURES | collab,avatars,guests,public_links,agents | Enabled optional features: `collab`, `avatars`, `guests`, `public_links`, `agents` |
| PITAYA_LOG_LEVEL | info | Minimum log level: `debug`, `info`, `warn` or `error` |
| OTEL_EXPORTER_OTLP_ENDPOINT | | When set, traces and metrics are exported over OTLP |
| PITAYA_TENANCY_MODE | single | `single` or `multi` (quotas, account caps, owner-billed vaults) |
| PITAYA_TENANCY_DEFAULT_VAULT_QUOTA | 0 / 1GiB (multi) | Size quota stored on new vaults |
| PITAYA_TENANCY_MAX_VAULTS_PER_USER / _MAX_DEVICES_PER_USER / _MAX_PENDING_INVITES_PER_VAULT / _MAX_SHARES_PER_VAULT | multi: 10 / 10 / 50 / 200 | Account caps (`403 limit_reached`); 0 = unlimited |
| PITAYA_VAULT_CREATION | everyone | `everyone` or `admins` (instance admins only) |
| PITAYA_AUTH_REGISTRATION_MODE | open | `open`, `first-user` or `closed` |
| PITAYA_AUTH_ACCESS_TOKEN_SECRET | | At least 32 chars and not a known default, or boot fails (only a warning outside production on a localhost URL or fake repos) |
| PITAYA_VAULT_KEY_SECRET | derived outside production | Wraps managed vault keys; required in production |
| PITAYA_SERVER_ENV | development | `development` or `production` |
| PITAYA_SERVER_PORT | 8080 | Listen port (`PORT` fallback) |
| PITAYA_SERVER_PUBLIC_URL | http://localhost:PORT | Public base URL used in email links (required in production) |
| PITAYA_SERVER_SITE_URL | | Origin of the website that may use the account session (`/account?return_to=`) |
| PITAYA_GITHUB_CLIENT_ID / _CLIENT_SECRET | | GitHub App of the GitHub connection and public profiles; empty turns both off |
| PITAYA_SERVER_DRAIN_DELAY | 0s | Time `/ready` reports 503 before streams are closed on shutdown |
| PITAYA_DATABASE_URL | postgres://pitaya:pitaya@localhost:5432/pitaya_sync?sslmode=disable | PostgreSQL connection (Neon: direct, not `-pooler`) |
| PITAYA_STORAGE_BACKEND | local | `disk` (only `_PATH`), `local`, `r2` or `s3` (plus `_ENDPOINT`, `_ACCESS_KEY`, `_SECRET_KEY`, `_BUCKET`, `_REGION`) |
| PITAYA_MAIL_DRIVER | none | `none`, `log`, `smtp` (`PITAYA_MAIL_HOST`...) or `resend` (`PITAYA_MAIL_RESEND_API_KEY`, optional `_RESEND_URL`); `PITAYA_MAIL_FROM` |
| PITAYA_FEATURE_EMAIL_VERIFICATION / _PASSWORD_RESET | auto | `auto` follows the mail driver; `true` without mail fails at boot |
| PITAYA_CORS_ALLOWED_ORIGINS / _ALLOW_CREDENTIALS | * / false | Credentials with `*` fail at boot |
| PITAYA_JOBS_SWEEP_INTERVAL | 1h | Blob janitor safety sweep |
| PITAYA_COLLAB_FLUSH_INTERVAL | 2s | Collab update flush interval |
| PITAYA_SUBSCRIPTION_ENABLED | false | Stripe enforcement (Stripe keys required in production) |
| PITAYA_DEVOPS_DISCORD_WEBHOOK_URL | | Optional Discord notifications |
| PITAYA_USE_FAKE_REPOS | false | In-memory repositories (not allowed in production) |

## Dependencies

- `go-chi/chi/v5` — HTTP router
- `go-chi/cors` — CORS middleware
- `golang-jwt/jwt/v5` — JWT generation/validation
- `google/uuid` — UUID generation
- `jackc/pgx/v5` — PostgreSQL driver + connection pool
- `golang-migrate/migrate/v4` — Migrations (embedded `iofs` source)
- `minio/minio-go/v7` — S3-compatible object storage client
- `coder/websocket` — WebSocket (collab real-time co-editing)
- `go.opentelemetry.io/otel` — Traces and metrics exported over OTLP
- `rs/zerolog` — Structured logging
- `caarlos0/env/v11` — Configuration
- `stripe/stripe-go/v86` — Optional billing
- `golang.org/x/image`, `golang.org/x/time` — Avatar decoding, rate limiting
- `stretchr/testify` — Test assertions
- `golang.org/x/crypto` — bcrypt

## Database

PostgreSQL 16. Schema is the sequence of `migrations/*.up.sql` (embedded in the binary; run with
`pitaya-sync migrate up`).

Core tables: `users`, `devices`, `refresh_tokens`, `user_tokens`, `auth_codes`, `registration_codes`, `account_sessions`, `account_page_links`, `github_connections`, `public_profiles`, `vaults`, `vault_members`,
`vault_groups`, `vault_group_members`, `vault_path_rules`, `vault_path_access`, `vault_invites`, `vault_keys`, `teams`, `team_members`, `team_invites`, `team_invite_vaults`, `file_snapshots`,
`file_deltas`, `file_latest`, `sync_events`, `device_vault_cursors`, `blob_uploads_pending`,
`blob_deletions`, `collab_documents`, `collab_updates`, `collab_presence`, `realtime_relay`,
`email_outbox`, `subscriptions`, `sync_event_watermark`.

Queries are generated with sqlc:

1. Add a migration in `migrations/` as a new numbered file (`000016_<change>.up.sql` + `.down.sql`
   after `000015`). The baseline is one file per entity (`000001_users` … `000012_template_shares`);
   once a database is deployed, never edit applied files. `000014` is the exception: it is `SELECT 1`
   so databases that have not applied the destructive vault-password drop keep identity columns and
   `vault_keys`. `000015` restores those objects with `IF NOT EXISTS`. If the original `000014`
   already ran, keys return only from backup.
2. Write the query in `internal/platform/postgres/queries/<area>.sql` with a `-- name: X :one|:many|:exec` header.
3. Run `make sqlc` (`go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0 generate`, config `sqlc.yaml`).
   Schema input is `migrations/`; output goes to
   `internal/platform/postgres/db` (commit it).
4. Map `db` rows to domain types in the matching `platform/postgres/*.go` repository.

PG NOTIFY trigger on `sync_events` insert for real-time event propagation.

Subscription updates also emit PG NOTIFY on `subscription_updates`. The runtime entitlement checker
caches only positive Dragon decisions and invalidates local cache entries from webhooks and database
notifications, so failed notifications fall back to the short TTL. A missing or expired subscription
resolves to Free. `GET /subscription/v1/usage` reports the plan, owned storage, vaults and devices.

A Stripe webhook is only a signal: with the subscription row locked, the server reads the current
subscription from Stripe and stores that state, so order and repetition do not matter. Never decide
from the event body or its date. When Stripe does not answer, the stored state stays and the webhook
returns `500`, so Stripe sends it again. The end of another subscription never changes the current one.
Checkout returns the page that is still open instead of a second one, and `409 already_subscribed`
while a subscription lives. Its return addresses must be on `PITAYA_SERVER_SITE_URL`.
Checkout takes only cards: Stripe activates a subscription before a slower method, such as boleto, is paid.
Adaptive Pricing stays off, because the price has its own currencies.

The website shows the plan through `/account/web/billing*`. Prices come from Stripe and are never in the code.
Reading the plan takes no lock, because a change holds the row while Stripe answers. A refund is made by hand
in the Stripe Dashboard; `endPaidBack` then ends the subscription. `stripetest.Server` is a local Stripe over HTTP
for tests of the whole flow; it goes in through `server.Infra.Stripe`.

## Current State

- Auth, devices, vaults/members/invites/keys, file sync (snapshots, deltas, batch, list paging),
  SSE, collab (JSON + binary frames), accounts/email, optional Stripe billing and Discord DevOps
  notifications are implemented.
- Restructured into feature packages + `platform/`; old `internal/usecase`, `internal/adapter`,
  `internal/port` and viper config are gone. Postgres access is sqlc-generated.
- Feature flags and tenancy (`single`/`multi`) with `/meta/v1/capabilities` (`product`, `first_account`,
  `registration_available`); guest role, groups and
  server-enforced path access; Argon2id/HKDF identity keys with recovery; vault tenant settings and storage quotas; `/account/v1/overview` and
  `/vaults/v1/{id}/overview`; gzip for JSON responses.
- `single` and `cluster` deployment modes; cluster is multi-instance safe (PG LISTEN/NOTIFY bus,
  advisory-locked jobs, HMAC collab tickets, drain on shutdown); both are covered by the E2E suite
  in CI. Production reference deployment is Render + Neon + R2 + Resend (`render.yaml`).
- Abuse protection presets (`server/protection.go`): client IP from `PITAYA_PROXY`, LRU-capped
  keyed limiters, per-user read/write/heavy buckets, upload concurrency and hourly byte budget,
  route-level body limits, SSE/collab caps, login throttle, bcrypt semaphore.
- Every error response is `{error, code}` (`httpx/errors.go` table, `codeForStatus` fallback).
- `main.go` → `server.Run`; `PITAYA_USE_FAKE_REPOS=true` runs fully in memory (not allowed in production).
- Logger middleware logs the chi route pattern (never the raw path); responses >= 400 are logged at
  Warn (4xx) or Error (5xx) with sanitized query, `client_ip` and user agent. `X-Request-ID` is
  accepted only when it is at most 64 chars of `[A-Za-z0-9_-]`. `SecurityHeaders` sets `nosniff`
  and `Cache-Control: no-store` on `/auth` and `/account`.

## API Reference

See `docs/api.md` for complete endpoint documentation.
