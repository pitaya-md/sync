# Pitaya Sync API Reference

Interactive reference: `GET /docs` (Swagger UI) and the OpenAPI 3.1 contract at `GET /docs/openapi.yaml`.
The spec is generated at process start from Huma operations registered next to the handlers
(`RegisterOpenAPI` in each feature package). Adding a route means registering that Huma operation
with the real request and response structs; the served spec updates from those registrations.
JSON handlers still run on chi. Binary uploads and downloads, the batch stream, SSE, the collab
WebSocket, HTML pages, avatar bytes, share ciphertext and the Stripe webhook keep their current
handlers and are registered with explicit OpenAPI operation descriptions.

Base URL: `http://localhost:8080`

## Common

### Error Response

Every error, including rate limits, body limits and panics, uses the same shape:

```json
{
  "error": "human readable message",
  "code": "machine_readable_code",
  "details": "any (optional)"
}
```

Clients should branch on `code`, never on `error`. When a handler has no specific code, the code
follows the status: `400 invalid_input`, `401 unauthorized`, `402 subscription_required`,
`403 forbidden`, `404 not_found`, `409 already_exists`, `410 gone`, `413 file_too_large`,
`429 rate_limited`, `503 unavailable` and `internal_error` for other `5xx`.

### Retry-After

`429` and `503` responses caused by a limit carry `Retry-After` (seconds) when the server knows
how long to wait: rate limiters report the time until a token is available, `server_busy` uses
`5`, the login lockout reports the remaining lockout. Clients should wait at least that long before
retrying the same request.

### Abuse protection

Limits depend on `PITAYA_PROTECTION` (see [configuration.md](configuration.md#protection)) and
are published under `limits` in [capabilities](#get-metav1capabilities).

| Limit | Scope | Response |
|-------|-------|----------|
| Requests | per client IP, every route | `429 rate_limited` |
| Sensitive routes (prelogin, register, login, password, email, key setup, invite and team invite preview) | per client IP | `429 rate_limited` |
| Registrations | per client IP per hour | `429 rate_limited` |
| Public pages (avatars, invite, share and template pages) | per client IP | `429 rate_limited` |
| Reads (GET/HEAD) and writes | per user | `429 rate_limited` |
| Heavy routes (overviews, `GET /state`, first `files/list` page, share publish, template writes) | per user | `429 rate_limited` |
| Concurrent uploads | per instance and per user | `503 server_busy` |
| Upload bytes per hour | per user | `429 upload_budget_exceeded`, or `413 upload_budget_exceeded` when one upload exceeds the whole budget |
| Concurrent batch downloads | per user | `503 server_busy` |
| SSE streams | per user and per instance | `503 server_busy` |
| Collab sockets | per user | `429 rate_limited` before the upgrade |
| Collab messages | per socket | close `4429` |
| Failed logins | per email + client IP | `429 too_many_attempts` |
| Password hashing | per instance | `503 server_busy` |

Body limits apply to every route: JSON bodies above `limits.max_json_body_bytes` return
`413 payload_too_large`; snapshot and share uploads accept up to `limits.max_upload_bytes`
(`413 file_too_large`) and avatars up to `limits.avatar_max_bytes`.

### Response headers

- `X-Request-ID` is echoed when the request sends one made of up to 64 letters, digits, `-` or
  `_`; otherwise the server generates one.
- `X-Content-Type-Options: nosniff` on every response.
- `Cache-Control: no-store` on every `/auth/...` and `/account/...` response.

### Authentication

Authenticated endpoints require:

- `Authorization: Bearer <access_token>` header
- `X-Device-ID: <uuid>` header

### Feature-gated endpoints

Optional features are switched off per server (see `GET /meta/v1/capabilities`). A route whose
feature is disabled returns:

`404`

```json
{
  "error": "feature disabled on this server",
  "code": "feature_disabled"
}
```

| Feature | Env | Routes |
|---------|-----|--------|
| collab | `collab` in `PITAYA_FEATURES` | `/sync/v1/vaults/{vaultID}/collab`, `/collab/tickets`, `/collab/peers`, `/presence` |
| avatars | `avatars` in `PITAYA_FEATURES` | `PUT/DELETE /account/v1/me/avatar`, `GET /avatars/v1/...` |
| guests | `guests` in `PITAYA_FEATURES` | Guest invites and assigning the `guest` role |
| public_links | `public_links` in `PITAYA_FEATURES` | `/sync/v1/vaults/{vaultID}/shares/...`, `/s/{id}`, `/share/v1/{id}`, `/template/v1/...` |
| email_invites | `PITAYA_MAIL_DRIVER` not `none` | Accepting by `invite_id` (`GET /vaults/v1/invites` and `GET /teams/v1/invites` return `[]` instead) |
| email_verification | `PITAYA_FEATURE_EMAIL_VERIFICATION` | `/account/v1/email/verify`, `/account/v1/email/confirm-change`, `POST /account/v1/me/email/verification`, `POST /auth/v1/register/code` |
| password_reset | `PITAYA_FEATURE_PASSWORD_RESET` | `/account/v1/password/forgot`, `/account/v1/password/reset/code` |

### Compression

JSON responses are gzip/deflate compressed when the client sends `Accept-Encoding`. Binary
downloads, batch responses and SSE are never compressed.

### Idempotent creates

`POST /vaults/v1/` and `POST /vaults/v1/{vaultID}/invites/` accept an optional client-generated
`id` (uuid). Retrying with the same `id` returns the existing resource instead of `409`:

- Vault: returns `201` with the existing vault when it is owned by the caller; `409` otherwise.
- Invite: returns `201` with the existing pending invite and a **new** `invite_token` / `invite_url`
  (the previous token stops working). `409` when the invite was already accepted or belongs to
  another vault, inviter or email.

### Common error codes

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Malformed body, header or query parameter |
| 400 | `code_invalid` | Sign-in code unknown, expired, used or sent with the wrong proof |
| 401 | `unauthorized` | Missing or malformed `Authorization` header |
| 401 | `token_invalid` | Access token invalid, expired or revoked (logout, device revoke, password change or reset) |
| 401 | `device_mismatch` | `X-Device-ID` does not match the token's device |
| 401 | `invalid_credentials` | Wrong email or password |
| 402 | `subscription_required` / `subscription_expired` | Reserved; sync uses plan quotas instead |
| 403 | `vault_access_denied` | Not a member of the vault (or a guest while guests are off for it) |
| 403 | `insufficient_role` | Role or path access does not allow the action |
| 403 | `domain_not_allowed` | Email domain not in the vault's `allowed_email_domains` |
| 403 | `email_not_verified` | Email-addressed invite or domain-restricted vault while the caller's email is unverified |
| 403 | `limit_reached` | Account cap reached: vaults, devices, pending invites or shares |
| 403 | `registration_closed` | Registration is closed |
| 404 | `not_found` | Resource not found (also a deleted file's latest version) |
| 404 | `feature_disabled` | Feature disabled on this server |
| 409 | `conflict` | File version conflict |
| 409 | `path_exists` | Rename target already exists |
| 409 | `already_exists` | Resource already exists (member, pending invite, `id` conflict) |
| 409 | `key_exists` | A vault key is already granted to that member |
| 409 | `keys_exist` | The account already has identity keys (`only_if_missing`) |
| 409 | `keys_not_set_up` | The account has no identity keys yet |
| 410 | `cursor_expired` | `since` / `Last-Event-ID` is older than the retained history; run a full resync |
| 410 | `invite_expired` | Invite has expired |
| 404 | `route_not_found` | The server has no such route; unlike `not_found`, it says nothing about a file |
| 411 | `length_required` | Upload without `Content-Length` |
| 413 | `payload_too_large` | JSON body above `limits.max_json_body_bytes` |
| 413 | `file_too_large` | Upload or batch above the file, upload or batch limit |
| 413 | `delta_too_large` | Delta above `limits.max_delta_bytes`; upload a snapshot instead |
| 413 / 429 | `upload_budget_exceeded` | Hourly upload byte budget exhausted (`429`) or smaller than this upload (`413`) |
| 429 | `rate_limited` | Rate limit hit; see `Retry-After` |
| 429 | `too_many_attempts` | Login locked after repeated failures; see `Retry-After` |
| 500 | `internal_error` | Unexpected server error |
| 503 | `server_busy` | Concurrency cap reached; retry after `Retry-After` |
| 507 | `quota_exceeded` | Storage quota exceeded (plan ceiling or multi-tenant vault quota) |
| 507 | `storage_full` | The disk of a server with `disk` storage is full; retry after its owner frees space |

---

## Health

### GET /health

**Response** `200`

```json
{
  "status": "ok"
}
```

### GET /ready

`200` `{"status":"ready"}`. `503` with `status` `draining` (shutdown in progress),
`database_unavailable` or `storage_unavailable`.

---

## Meta

### GET /meta/v1/capabilities

Public. Lets clients adapt to the server configuration. While the server has no
accounts, `Cache-Control` is `no-store`. After the first account exists, it is
`public, max-age=60`. If the database cannot be reached, the response is `503`
`database_unavailable`.

**Response** `200`

```json
{
  "product": "pitaya-sync",
  "version": "string",
  "protocol": {
    "min": 1,
    "max": 1
  },
  "tenancy_mode": "single|multi",
  "features": {
    "collab": true,
    "avatars": true,
    "guests": true,
    "public_links": true,
    "agents": true,
    "agent_editing": true,
    "vault_summary": true,
    "history_cleanup": true,
    "account_events": true,
    "teams": true,
    "team_invite_vaults": true,
    "team_vault_members": true,
    "email": true,
    "email_invites": true,
    "email_verification": true,
    "password_reset": true,
    "registration_code": true,
    "public_profiles": false,
    "subscription": false,
    "registration_mode": "open|first-user|closed",
    "registration_available": true,
    "first_account": false,
    "account_page": true,
    "browser_sign_in": true,
    "vault_creation": "everyone|admins"
  },
  "limits": {
    "max_file_size": 26214400,
    "max_upload_bytes": 26214400,
    "max_json_body_bytes": 2097152,
    "max_delta_bytes": 1048576,
    "avatar_max_bytes": 5242880,
    "batch_max_items": 200,
    "batch_max_bytes": 67108864,
    "max_concurrent_uploads_per_user": 2,
    "upload_bytes_per_hour": 524288000,
    "max_event_streams_per_user": 8,
    "max_collab_sockets_per_user": 16,
    "default_vault_quota_bytes": 1073741824,
    "max_vaults_per_user": 10,
    "max_devices_per_user": 10,
    "protection": "off|standard|strict"
  }
}
```

The example shows `PITAYA_PROTECTION=standard` in multi-tenant mode. `email` and `email_invites`
are `true` when `PITAYA_MAIL_DRIVER` is `log`, `smtp` or `resend`. Limits that are `0` (disabled)
are omitted, except the size limits, batch limits and `protection`, which are always present.

`product` is always `pitaya-sync`. Older servers omit it; a client may still accept the response
when `protocol` and `features` are present.

`features.first_account` is `true` while the `users` table is empty. `features.registration_available`
says whether a registration made now would be accepted: `open` is always `true`, `closed` is always
`false`, and `first-user` follows `first_account`. `features.browser_sign_in` says that the
server has the `GET /sign-in` page.

`protocol.min` and `protocol.max` are the sync protocol versions this server speaks. The current
protocol is `1`. A client whose own protocol is outside `[min, max]` must refuse to sync and ask
the user to update the app or the server.

---

## Auth

### Key model

Every account has an X25519 identity keypair. The server never sees the account password nor
anything that can unwrap the private key:

- `master = Argon2id(password, kdf_salt, memory 65536 KiB, iterations 3, parallelism 1, 32 bytes)`
- `authKey = HKDF-SHA256(master, info "cortex/auth/v1")`, sent as `password` (base64url, no padding)
- `wrapKey = HKDF-SHA256(master, info "cortex/wrap/v1")` wraps the private key with AES-256-GCM
  (`encrypted_private_key` = nonce(12) || ciphertext || tag(16))
- `recovery_wrapped_private_key` wraps the same private key with a key derived from the recovery
  key (`info "cortex/recovery/v1"`)

Accounts created without `kdf_salt` are `kdf_version: 0` (legacy: the raw password is sent and no
identity is stored). Accounts created with `kdf_salt` only are `kdf_version: 1` and store no
identity until the client calls `PUT /account/v1/me/keys`. Clients upgrade either form with that
route. Binary fields are standard base64 in responses; requests also accept unpadded and URL-safe
base64.

### POST /auth/v1/prelogin

Rate limited like login.

**Request** `{ "email": "string" }`

**Response** `200`

```json
{
  "kdf_version": 1,
  "kdf_salt": "<base64 16 bytes, omitted for kdf_version 0>",
  "kdf": { "algorithm": "argon2id", "memory_kib": 65536, "iterations": 3, "parallelism": 1 }
}
```

Unknown emails get `kdf_version: 1` with a deterministic fake salt (first 16 bytes of
`HMAC-SHA256(server JWT secret, "prelogin:" + lowercased email)`), so the response does not reveal
whether a modern account exists.

### POST /auth/v1/register/code

Emails a code that confirms the address of a new account. Only on servers that announce
`features.registration_code`, which follows `email_verification`; elsewhere it is `404 feature_disabled`.

```json
{ "email": "string", "locale": "en|pt-BR (optional)" }
```

**Response** `202`

```json
{ "expires_in": 900, "resend_in": 60 }
```

The answer, its limits and its time are the same for every address. An address that already has an
account gets an email that says so, without a code. No account and no plain address is stored until the
code is used. The email is sent before the answer, so `202` means that the mail server took it.

A code has 8 characters, belongs to one address, and accepts 5 wrong tries. A new one replaces it and
starts the tries again. Send the code as typed: case, spaces and the hyphen do not matter.

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Invalid email |
| 403 | `registration_closed` | As in `POST /auth/v1/register` |
| 429 | `code_recently_sent` | Less than a minute since the last email to this address, see `Retry-After`. That code still works |
| 429 | `too_many_attempts` | 5 emails to this address within an hour, see `Retry-After` |
| 429 | `rate_limited` | Per-IP registration or sensitive limit |
| 503 | `email_not_sent` | The mail server did not take the email. It does not count for the limits of the address, so the person can try again |

### POST /auth/v1/register

**Request**

```json
{
  "email": "string",
  "password": "string (authKey for kdf_version 1)",
  "display_name": "string",
  "locale": "en|pt-BR (optional)",
  "code": "7F3K-9QXM (needed with features.registration_code)",
  "kdf_salt": "<base64 16 bytes, optional>",
  "public_key": "<base64 32-byte X25519 key>",
  "encrypted_private_key": "<base64>",
  "recovery_wrapped_private_key": "<base64, optional>"
}
```

Register accepts three forms:

- no `kdf_salt` and no key fields: legacy `kdf_version: 0`
- `kdf_salt` only: `kdf_version: 1` with no identity keys
- `kdf_salt` plus `public_key` and `encrypted_private_key` (`recovery_wrapped_private_key` optional):
  `kdf_version: 1` with identity

Any other mix is `400 invalid_input`.

With `features.registration_code`, `code` comes from `POST /auth/v1/register/code` and the account starts
with a confirmed email. The code is checked before anything is said about the address.

**Response** `201`

```json
{
  "user_id": "uuid",
  "email": "string",
  "display_name": "string"
}
```

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Invalid input, or a legacy (`kdf_version: 0`) password longer than 72 bytes |
| 400 | `email_code_invalid` | Wrong, used, replaced or expired code, or one after 5 wrong tries |
| 403 | `email_code_required` | `code` is missing on a server that needs it |
| 403 | `registration_closed` | `PITAYA_AUTH_REGISTRATION_MODE` is `closed`, or `first-user` and a user exists |
| 409 | `user_exists` | Email already registered |
| 429 | `rate_limited` | Per-IP sensitive limit, and the registration limit on servers without codes |
| 503 | `server_busy` | Password hashing capacity exhausted |

The first account created on a server becomes the instance admin (`is_instance_admin`).

### POST /auth/v1/login

**Request**

```json
{
  "email": "string",
  "password": "string",
  "device_id": "uuid",
  "device_name": "string",
  "device_type": "string"
}
```

**Response** `200`

```json
{
  "access_token": "string",
  "refresh_token": "string",
  "user_id": "uuid",
  "email": "string",
  "display_name": "string",
  "avatar_url": "string (omitted when unset)",
  "email_verified": true,
  "locale": "en",
  "kdf_version": 1,
  "public_key": "<base64> | null",
  "encrypted_private_key": "<base64> | null"
}
```

`public_key` and `encrypted_private_key` are `null` when the account has no identity yet
(`kdf_version: 0`, or `kdf_version: 1` registered with salt only).

`kdf_version: 1` accounts are verified against a SHA-256 of the derived auth key; accounts still
stored with bcrypt are rehashed on the next successful login. Unknown emails run the same
comparison, so timing does not reveal whether an account exists.

After `PITAYA_PROTECTION_LOGIN_FAILURES_BEFORE_LOCKOUT` failures for the same email and client IP,
login is locked for 1 minute, doubling with each further failure up to 1 hour. A successful login
clears the counter.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Invalid input or device_id |
| 401 | `invalid_credentials` | Invalid credentials |
| 403 | `device_revoked` | Device has been revoked |
| 403 | `limit_reached` | New device above `PITAYA_TENANCY_MAX_DEVICES_PER_USER` |
| 409 | `device_conflict` | `device_id` belongs to another account; generate a new one |
| 429 | `too_many_attempts` | Login locked; `Retry-After` carries the remaining lockout |
| 503 | `server_busy` | Password hashing capacity exhausted |

### GET /sign-in

HTML page where a person signs in or creates an account for an app that opened it in the browser.

| Query | Required | Rule |
|-------|----------|------|
| `redirect_uri` | Yes | One of the addresses of `POST /auth/v1/authorize` |
| `code_challenge` | Yes | 43 base64url characters |
| `code_challenge_method` | Yes | `S256` |
| `state` | Yes | 16 to 128 characters of `A-Z a-z 0-9 _ -`, returned unchanged |
| `device_name` | No | Up to 64 characters, only shown on the page |
| `mode` | No | `sign_in` (default) or `register` |
| `lang` | No | `en` or `pt-BR`; otherwise `Accept-Language` |

A parameter that is missing, repeated or outside its rule gives an error page with status `400`. It has
no form and never redirects. The first account of a server opens on registration.

The page derives the auth key in the browser and sends only that key. The exception is a legacy
`kdf_version: 0` account, which sends its password as in `POST /auth/v1/login`. An account created here
has a salt and no identity keys: the app creates them with `PUT /account/v1/me/keys` and
`only_if_missing`. At the end the browser goes to `redirect_url`. Going back to the page within 120
seconds shows the code, for an app that the browser cannot reach.

### POST /auth/v1/authorize

Creates a single-use code for an app that signs in through the browser: authorization code with PKCE
(RFC 7636) and a return address on the same computer (RFC 8252). It opens no session and registers no
device. Rate limited, and failed passwords count for the same lockout as `POST /auth/v1/login`.

```json
{
  "email": "user@example.com",
  "password": "auth key, as in login",
  "redirect_uri": "http://127.0.0.1:51123/signed-in",
  "code_challenge": "base64url(SHA-256(code_verifier)), 43 characters",
  "code_challenge_method": "S256",
  "state": "16 to 128 characters of A-Z a-z 0-9 _ -"
}
```

`redirect_uri` is exactly `http://127.0.0.1:{port}/signed-in`, `http://[::1]:{port}/signed-in` (port
1024 to 65535) or `pitaya://sign-in`. Nothing else is accepted, `localhost` included, and no setting
adds an address.

**Response** `200`

```json
{
  "code": "string",
  "redirect_url": "http://127.0.0.1:51123/signed-in?code=...&state=...",
  "expires_in": 120
}
```

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | A field is missing or outside the rules |
| 401 | `invalid_credentials` | Wrong email or password |
| 429 | `too_many_attempts` | Locked out, see `Retry-After` |
| 503 | `server_busy` | Password hashing is saturated, see `Retry-After` |

Changing or resetting the password drops the pending codes of the account.

### POST /auth/v1/token

Exchanges a code for a session and registers the device.

```json
{
  "code": "string",
  "code_verifier": "43 to 128 characters of A-Z a-z 0-9 - . _ ~",
  "redirect_uri": "the same address sent to authorize",
  "device_id": "uuid",
  "device_name": "string",
  "device_type": "string"
}
```

**Response** `200`: the same body as `POST /auth/v1/login`.

| Status | Code | Condition | Code spent |
|--------|------|-----------|------------|
| 400 | `invalid_input` | A field is missing or outside the rules | No |
| 400 | `code_invalid` | Unknown, expired or used code | |
| 400 | `code_invalid` | `code_verifier` or `redirect_uri` does not match | Yes |
| 403 | `limit_reached` | Device limit of the account | No |
| 409 | `device_conflict` | The device id belongs to another account | No |

After `device_conflict`, generate a new `device_id` and send the same code again.

### POST /account/v1/page-link

Needs the usual token and `X-Device-ID`. Creates a code that opens the account page as the signed-in
person. Open `{server}/account#code=<code>` in the browser: the fragment never reaches the server.

**Response** `201`

```json
{
  "code": "string",
  "expires_in": 60
}
```

The code works once. `401 token_revoked` means that the device was signed out in the meantime. Do not
offer the page until the server announces `features.account_page`.

`{server}/account#forgot` opens the forgotten password, also in a browser that is signed in to the page.
`#forgot=<email>`, percent-encoded, fills the email in.

`{server}/account#delete` opens the deletion of the account, with `return_to` for the way back.

`{server}/account#register` opens the sign-up, for a site that links to it. The person needs no app: the
page asks for the code of the email when the server needs it, creates the account with
`POST /auth/v1/register` (`kdf_salt` only) and signs in to itself. A browser
that is already signed in to the page shows that account. When registration is closed, the page says so.
`?lang=en` or `?lang=pt-BR` before the `#` chooses the language; without it the browser does.

### /account/web

Routes of the account page, and some of them of one website. The session is an `HttpOnly`,
`SameSite=Strict` cookie that lasts one hour, or 30 days for who came from
that website, and gives access to nothing else: every other route still
needs `Authorization`. Requests from another origin get `403 cross_origin`, reads included, and a body
that is not JSON gets `415 unsupported_media_type`.

The website of `PITAYA_SERVER_SITE_URL` may read and end the session, and use `/me`, `/me/avatar`,
`/me/email/verification`, `/sessions`, `/github`, `/profile`, `/devices` and `/usage`, with `credentials: "include"`. It gets
`403 cross_origin` on what opens a session or touches the password, the email or the keys, which stays on
the page of the server.

| Route | Purpose |
|-------|---------|
| `POST /account/web/session` | Sign in with `email` and `password` (the auth key), with the login throttle. `remember: true` keeps the session for 30 days, and a sign-in over such a session of the same account keeps that |
| `POST /account/web/session/link` | Sign in with the `code` of an app. `409 other_account` carries the `email` of the code when the browser is signed in to another account; send `replace_account: true` to go on |
| `GET /account/web/session` | `{email, expires_at, from_app}`, or `401 session_expired` |
| `DELETE /account/web/session` | Sign out |
| `GET`, `PATCH /account/web/me` | As `/account/v1/me/` |
| `PUT`, `DELETE /account/web/me/avatar` | As `/account/v1/me/avatar`; any other type than the four images is `415` |
| `POST /account/web/me/email`, `/me/email/verification` | As `/account/v1/me/email` |
| `PUT /account/web/me/password` | As `/account/v1/me/password`. The session that asks stays open, and so does the device that opened the page; the other sessions and devices are signed out. Without such a device, every device is |
| `GET /account/web/me/keys` | As `/account/v1/me/keys`. `401 session_not_recent`, with the `email`, when the person signed in more than an hour ago |
| `PUT /account/web/me/recovery` | `{current_password, recovery_wrapped_private_key}` → `200` keys shape. `401 invalid_credentials` for a wrong password, `409 keys_not_set_up` without a private key wrapped by the password |
| `GET /account/web/sessions` | The browsers that are signed in: `[{id, browser, created_at, expires_at, is_current}]`. `browser` is a name such as `Firefox, Linux`, or empty |
| `DELETE /account/web/sessions/{sessionID}` | Sign out a browser |
| `POST /account/web/github/start` | `{url}`, the address of GitHub that asks the person. GitHub returns to `<site>/account/github?code=&state=`, within 10 minutes |
| `POST /account/web/github` | `{code, state}` → the profile. Only the session that started may finish. `400 github_refused`, `409 github_in_use` when another account has that GitHub account, `409 github_connected` when this one has a different one, `503 github_unavailable` |
| `DELETE /account/web/github` | Disconnect GitHub. Deletes the public profile too |
| `GET /account/web/profile` | `{enabled, bio, site, github: {id, login, connected_at} \| null}` |
| `PUT /account/web/profile` | `{enabled, bio, site}` → the profile. `bio` has up to 160 characters on one line, `site` is an `https` address or empty. `409 github_required` without GitHub |
| `GET`, `POST /account/web/me/deletion` | See [Deleting an account](#deleting-an-account). Refused to the website |
| `GET /account/web/devices`, `PATCH`, `DELETE /account/web/devices/{deviceID}` | As `/devices/v1`. `is_current` marks the device that opened the page, which cannot be removed here |
| `GET /account/web/usage` | As `/subscription/v1/usage` |
| `GET /account/web/billing`, `POST /account/web/billing/refresh`, `/billing/checkout`, `/billing/portal` | The paid plan, see [Billing on the website](#billing-on-the-website) |

The page sends the id of the account it shows in `X-Account-ID` on the routes from `/me` down. A change
without it, or any request whose id is not that of the session, is `409 other_account` with the `email`
of the session, because all tabs share one cookie.

`GET /account?lang=en|pt-BR` serves the page. Its HTML is the same for everyone and holds no personal
data; the page asks for it afterwards.

`GET /account?return_to=<address>` goes to that address once the person is signed in, also after a sign-up
or a new password. The address must start with the `PITAYA_SERVER_SITE_URL` of the server and a `/`, and
may have a query; any other is ignored.

A wrong password in an email change, a password change, a new recovery key or `PUT /account/v1/me/keys` counts as a failed
login of that email and address, so it can answer `429 too_many_attempts` with `Retry-After`.

Changing or resetting the password and signing out of every device end all page sessions and pending
codes of the account. Signing out or removing one device ends those that it opened.

### Deleting an account

`GET /account/web/me/deletion` shows what the deletion does:

```json
{
  "shared_vaults": [{"id": "uuid", "name": "Work", "people": 2, "new_owners": [{"user_id": "uuid", "display_name": "Ana", "email": "ana@example.com"}]}],
  "shared_teams": [],
  "deleted_vaults": ["Diary"],
  "deleted_teams": [],
  "passed_vaults": ["Plans"],
  "has_plan": true,
  "instance_admin": false
}
```

`people` leaves out the owner. The new owner of a vault is a member who is not a guest and, in a private
vault, already has its key; the list is empty when nobody fits. `passed_vaults` belong to the team of
another person and go to the owner of that team.

`POST /account/web/me/deletion` deletes the account at once, without a way back. Each shared vault and
team needs one decision, a new owner or `delete`:

```json
{
  "password": "auth key, as in login",
  "vaults": [{"id": "uuid", "new_owner": "uuid"}],
  "teams": [{"id": "uuid", "delete": true}]
}
```

`204` when the account is gone. Any error leaves everything as it was, so the same request can be sent again.

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | A decision with both or neither of `new_owner` and `delete` |
| 401 | `invalid_credentials` | Wrong password. Counts for the login lockout |
| 409 | `ownership_pending` | The decisions do not match the shared vaults and teams of this moment; read the preview again |
| 409 | `instance_admin` | The administrator of the server cannot leave while there are other accounts |
| 503 | `billing_unavailable` | Stripe did not confirm the end of the plan |

The open checkout and the subscription end in Stripe, without a refund. Stripe keeps its record of the
customer and of the payments. Published notes that the person made in the vaults of others are revoked.
What the person wrote in the vaults of others stays, under the name `Deleted account`. The email is free
for a new account.

### GET /profiles/v1/{login}

Public. The profile of the person who connected that GitHub login and turned the profile on, or `404`.
Everything else about the account stays private. An answer may be kept for 5 minutes.

```json
{
  "github_id": 7,
  "login": "lia",
  "name": "Lia",
  "avatar_url": "/profiles/v1/lia/avatar/0123456789abcdef.jpg",
  "bio": "Makes themes",
  "site": "https://lia.dev"
}
```

`github_id` is the number of the GitHub account, which stays the same when the login changes. A server
without `PITAYA_GITHUB_CLIENT_ID` answers `404 feature_disabled` here and on `/account/web/github` and
`/account/web/profile`, and `public_profiles` is `false` in the capabilities.

### POST /auth/v1/token/refresh

**Request**

```json
{
  "refresh_token": "string"
}
```

**Response** `200`

```json
{
  "access_token": "string",
  "refresh_token": "string"
}
```

Rotation happens in one transaction: the presented token is consumed and a new one is issued.
Presenting the same refresh token again within 30 seconds of its rotation (for example a retry
after a lost response, or two tabs racing) returns a fresh pair instead of triggering reuse
detection. After that window, it returns a fresh pair only while nobody used the token that replaced
it, because that means that the answer was lost: the unused replacement is then revoked. Otherwise a
rotated token counts as reuse.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 401 | `invalid_credentials` | Unknown refresh token |
| 401 | `token_expired` | Token expired |
| 401 | `token_reuse` | Token reuse detected on an active device, all sessions revoked |
| 401 | `account_deleted` | The account of the token was deleted. Only who holds a token of the account that was valid at the deletion gets this, until the token would have expired; anyone else gets `invalid_credentials` |
| 403 | `device_revoked` | The token's device was revoked |

Refresh loads the device before deciding that a revoked refresh token is reuse.
A removed device therefore gets `403 device_revoked` even though revoke also
marks its refresh tokens revoked. Logout leaves the device active, so a later
refresh of that token is still `401 token_reuse`.

### POST /auth/v1/logout

Requires authentication.

**Request**

```json
{
  "all_devices": false
}
```

**Response** `200`

```json
{
  "status": "ok"
}
```

Logout revokes the refresh tokens and, immediately, the access tokens of the device (or of every
device with `all_devices`); revoked access tokens get `401 token_invalid` on every instance. The
same immediate revocation applies to device revoke, password change (every device except the
current one) and password reset (every device).

Access tokens are HS256 JWTs; validation requires the configured issuer, `exp` and `iat`, with a
30 second leeway.

### POST /auth/v1/agent-token

Public, rate limited like the other sensitive auth routes. Exchanges an agent access id and the
32-byte `auth` secret for a 15 minute access token. There is no refresh token.

```json
{ "id": "uuid", "auth": "base64url" }
```

`200` returns `access_token`, `expires_in`, `vault_id`, `mode`, `all_folders`, `folders`,
`memory_folder` and `encrypted_vault_key`. On a managed vault that field is the raw vault key. Unknown id, wrong secret
and revoked access all return `401 agent_access_invalid`.

---

## Subscription

Subscription enforcement is optional and disabled by default for self-hosted deployments. When
`PITAYA_SUBSCRIPTION_ENABLED=true`, every account can use sync. Accounts without an active
subscription are on the **Free** plan. An active subscription is the **Dragon** plan.
Free starts at 100 MiB of storage across vaults the account owns, 3 owned vaults and 5 devices.
Dragon starts at 1 GiB, 5 owned vaults and 8 devices. Those ceilings are configurable.
Storage counts snapshots, deltas, note shares and team images owned by the account. A write that would pass the owner's storage
ceiling returns `507 quota_exceeded`. Reads, deletes and renames stay available. Creating a vault
or registering a device above the plan ceiling returns `403 limit_reached`. Multi-tenant vault
quotas still apply on top of the plan ceiling.

### POST /subscription/v1/checkout

Requires authentication.

Returns a Stripe Checkout page for the authenticated user. A page that is still open is returned again,
so two tabs cannot pay twice. Both addresses must be on `PITAYA_SERVER_SITE_URL`; `completion_url` is
optional and defaults to `return_url`.

**Request**

```json
{
  "return_url": "https://pitaya.example.com/pricing",
  "completion_url": "https://pitaya.example.com/account"
}
```

**Response** `200`

```json
{
  "checkout_url": "https://..."
}
```

**Errors**

| Status | Condition |
|--------|-----------|
| 400 | A return address is missing or not on `PITAYA_SERVER_SITE_URL` |
| 401 | Unauthorized |
| 409 | `already_subscribed`: the account already has a subscription |

### GET /subscription/v1/status

Requires authentication.

**Response** `200`

When a subscription exists:

```json
{
  "status": "active",
  "entitled": true,
  "plan": "dragon",
  "current_period_start": "2026-06-01T00:00:00Z",
  "current_period_end": "2026-07-01T00:00:00Z",
  "entitlement_expires_at": "2026-07-03T00:00:00Z",
  "billing_cycle": "MONTHLY",
  "plan_product_id": "price_..."
}
```

When no subscription exists:

```json
{
  "status": "none",
  "entitled": false,
  "plan": "free"
}
```

`plan` is `free` or `dragon`. `entitled` stays true only while the Dragon subscription is active.

### GET /subscription/v1/usage

Requires authentication. Reports the caller's plan and current use.

**Response** `200`

```json
{
  "plan": "free",
  "storage_used_bytes": 1048576,
  "storage_limit_bytes": 104857600,
  "vaults_owned": 1,
  "vaults_limit": 3,
  "devices": 2,
  "devices_limit": 5
}
```

`storage_used_bytes` is the sum of `storage_used_bytes` on vaults the caller owns. Limits are the
effective ceilings after any multi-tenant account caps.

### Billing on the website

These routes need the session of the account page and exist only with subscriptions on.

`GET /account/web/billing` shows the plan with what Stripe says now. When Stripe does not answer, it shows
the stored plan with `details_missing: true`. `POST /account/web/billing/refresh` reads the same from Stripe
and stores it, so a person who returns from the payment does not wait for the webhook; without Stripe it is
an error and the stored plan stays.

```json
{
  "plan": "dragon",
  "status": "active",
  "can_subscribe": false,
  "can_manage": true,
  "payment_problem": false,
  "amount": 200,
  "currency": "usd",
  "interval": "month",
  "interval_count": 1,
  "renews_at": "2026-07-01T00:00:00Z"
}
```

`status` is the one of Stripe, or `none`. `amount` is in the smallest unit of the currency. `ends_at` replaces
`renews_at` when the person cancelled and the paid time still runs. With `payment_problem` the payment failed:
send the person to the portal, because checkout answers `409 already_subscribed` until that subscription ends.

`POST /account/web/billing/checkout` is `POST /subscription/v1/checkout`.

`POST /account/web/billing/portal` takes `{"action": "card", "return_url": "https://..."}` and returns
`{"portal_url": "https://..."}`, a page of Stripe. `action` is `card`, `invoices` (also pays an open invoice) or
`cancel`. The address must be on `PITAYA_SERVER_SITE_URL`. An account that never subscribed gets
`402 subscription_required`. The customer portal needs a configuration in the Stripe Dashboard that allows
card changes, the invoice history and cancellation at the end of the period.

### POST /webhooks/stripe

Public endpoint called by Stripe. The server validates the `Stripe-Signature` header with the Stripe
webhook endpoint secret before processing the raw body.

Handled events:

- `checkout.session.completed`
- `customer.subscription.created`
- `customer.subscription.updated`
- `customer.subscription.deleted`
- `customer.updated`: a new default card also pays the subscription
- `charge.refunded`: a whole refund of the last invoice ends the subscription at once; part of it, or of an
  older invoice, does not
- `charge.dispute.created`: as a whole refund, except for inquiries (`warning_*`)

The body only says what changed. The server reads its current state from Stripe, so events
may arrive in any order. Duplicate webhook event IDs return `200` without a second effect. When Stripe
does not answer, the stored plan stays and the response is `500`, so Stripe sends the event again.

### Subscription Errors

Sync itself does not require a Dragon subscription. An expired subscription returns the account to
Free. Writes above the storage ceiling return `507 quota_exceeded`.

---

## Devices

All endpoints require authentication.

### GET /devices/v1/

**Response** `200`

```json
[
  {
    "id": "uuid",
    "device_name": "string",
    "device_type": "string",
    "last_seen_at": "string",
    "created_at": "string",
    "revoked": false,
    "is_current": true
  }
]
```

### GET /devices/v1/{deviceID}

**URL Params**: `deviceID` (uuid)

**Response** `200`

```json
{
  "id": "uuid",
  "device_name": "string",
  "device_type": "string",
  "last_seen_at": "string",
  "created_at": "string",
  "revoked": false
}
```

**Errors**

| Status | Condition |
|--------|-----------|
| 404 | Device not found |

### DELETE /devices/v1/{deviceID}

**URL Params**: `deviceID` (uuid)

**Response** `204` (no body)

Revoking a device also revokes its refresh tokens. The next refresh from that
device returns `403 device_revoked`.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 404 | | Device not found |
| 403 | `device_revoked` | Device already revoked |

### PATCH /devices/v1/{deviceID}

**URL Params**: `deviceID` (uuid)

**Request**

```json
{
  "device_name": "string"
}
```

**Response** `200`

```json
{
  "id": "uuid",
  "device_name": "string",
  "device_type": "string",
  "last_seen_at": "string",
  "created_at": "string",
  "revoked": false
}
```

**Errors**

| Status | Condition |
|--------|-----------|
| 400 | Invalid input |
| 404 | Device not found |

---

## Agent access

The app creates a vault-scoped agent access. The agent token is refused on every route except
file list, file info, batch download, latest file download, delta download, changes and snapshot
upload. In mode `edit` it may also delete and rename files.

| Field | Values | Meaning |
|-------|--------|---------|
| `mode` | `read` (default), `edit` | `read` writes only in the memory folder. `edit` also creates, changes, moves and deletes notes in the folders of the access |
| `all_folders` | `false` (default), `true` | `true` reaches everything its creator reaches, restricted folders and folders made later included. `folders` must be empty |
| `folders` | up to 50, each ending in `/` | Empty means none: only the memory folder |
| `memory_folder` | one folder | Always readable and writable |

The access never goes past what its creator can do at that moment. A path with a part that begins
with a dot, such as `.pitaya/`, is always out of reach.

Rules for every write with an agent token:

- The path ends in `.md`, is NFC and has no empty, dot or control parts (`403 agent_not_allowed`).
- The base version is required (`400 invalid_input`): `X-Base-Version` on upload and delete,
  `base_version` on rename. `0` means that no live note is there. A different version is `409 conflict`.
- An upload holds at most 1 MiB in mode `edit` and 64 KiB in mode `read` (`413 file_too_large`).
- A new path that differs from an existing note or folder only by case is `409 path_exists`.
- A rename does not cross folder access rules (`403 agent_not_allowed`), does not take the path of a
  deleted note that still has versions (`409 path_exists`), and takes the note's comments along.
- Each access has 60 writes a minute, 600 an hour and 30 deletions an hour, counted by each server
  instance (`429 rate_limited` with `Retry-After`).

The newest version written by a device that is not an agent survives the limit of versions per file.
A manual history cleanup still removes it.

The folders of an access never follow a rename. The server only sees single files move, so it cannot
tell a renamed folder from one file that leaves it.

### POST /vaults/v1/{vaultID}/agents/

Creates an access. Repeating the same `id` and body returns `200`.
`encrypted_vault_key` is required on an `e2e` vault and must be omitted on a `managed` vault.
`mode` and `all_folders` are optional.

### GET /vaults/v1/{vaultID}/agents/

Lists active accesses. A member sees their own; owner and admin see every access.

### PATCH /vaults/v1/{vaultID}/agents/{agentID}

Changes any of `name`, `mode`, `all_folders`, `folders` and `memory_folder`; `all_folders` and
`folders` go together. Returns the access, with `changed_at`. The change holds from the next request
of the agent, with the same secret. Only the creator can change an access: for anyone else in the
vault it is `404 not_found`.

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Unknown mode, invalid folder, `all_folders` with folders or only one of the two |
| 403 | `insufficient_role` | The creator cannot read, or in mode `edit` write, all of a folder that the change adds |
| 404 | `not_found` | Unknown, revoked or created by another person |

### GET /vaults/v1/{vaultID}/agents/{agentID}/changes

Lists the notes that an agent wrote, moved or deleted, so that an app can undo it. The server cannot
read notes, so it only names versions. For the creator of the access and for `owner` and `admin`, in
the folders that the caller reads. It also answers after the access ended. Files whose path has a part
that begins with a dot are left out.

Query: `limit` (default 200, max 500) and `cursor`, the `next_cursor` of the page before. A page can
have fewer notes than `limit` and still have a next one.

```json
{
  "changes": [
    {
      "path": "Projects/plan.md",
      "version": 9,
      "deleted": false,
      "deleted_by_agent": false,
      "moved_from": null,
      "changed_at": "2026-12-31T02:00:00Z",
      "runs": [
        { "start": "changed", "before_version": 8, "first_version": 9, "last_version": 9 },
        { "start": "changed", "before_version": 1, "first_version": 2, "last_version": 3 }
      ]
    }
  ],
  "next_cursor": null
}
```

A run is a row of versions by the agent with nobody else between them. Runs come newest first. `start`
says what was there before:

- `changed`: `before_version` is the text right before the run.
- `created`: the agent created the note, also over a deleted one.
- `unknown`: a version beside the run is missing, and nobody can tell whose it was. Do not undo it
  without a person.

A move, a deletion and a restore use a version number without a text. Such a number counts as known
only while its event is kept (`PITAYA_SYNC_EVENT_RETENTION`). `moved_from` is the place before the moves
of the agent, when nobody moved or deleted the note after them.

### DELETE /vaults/v1/{vaultID}/agents/{agentID}

Revokes the access. The creator, owner and admin can do this. Repeating the delete returns `204`.

## Vaults

All endpoints require authentication. When subscriptions are enabled, vault mutations use the
caller's plan ceilings instead of requiring a Dragon subscription.

### Vault object

```json
{
  "id": "uuid",
  "name": "string",
  "description": "string",
  "icon": "string",
  "owner_id": "uuid",
  "team_id": null,
  "encryption_mode": "e2e",
  "role": "owner|admin|editor|viewer|guest",
  "member_count": 3,
  "has_key": true,
  "allowed_email_domains": ["example.com"],
  "allow_guests": true,
  "storage_used_bytes": 1048576,
  "storage_quota_bytes": null,
  "created_at": "2006-01-02T15:04:05Z",
  "updated_at": "2006-01-02T15:04:05Z"
}
```

- `has_key`: the caller can read the vault key. Managed vaults always report `true` for a member.
- `encryption_mode`: `e2e` or `managed`, chosen at creation and never changed.
- `team_id`: the owning team, or `null` for a personal vault.
- `allowed_email_domains`: empty means any domain can be invited/accept.
- `storage_quota_bytes`: `null` means unlimited; only enforced in multi-tenant mode.
- `member_count` and `has_key` are filled by `GET /vaults/v1/` and on create; single-vault reads
  (`GET`, `PATCH`, invite accept, overview) currently return `0` / `false`.

### POST /vaults/v1/

**Request**

```json
{
  "id": "uuid, optional (idempotency)",
  "name": "string",
  "description": "string",
  "icon": "string",
  "team_id": "uuid, optional",
  "encryption_mode": "e2e|managed",
  "encrypted_vault_key": "base64 string, optional on e2e vaults"
}
```

**Response** `201` (vault object, `role: "owner"`)

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | | Invalid input, missing `encryption_mode`, invalid `id` or non-base64 encrypted_vault_key. Managed vaults reject `encrypted_vault_key`. |
| 403 | `insufficient_role` | `PITAYA_VAULT_CREATION=admins` and the caller is not an instance admin |
| 409 | | `id` already used by a vault the caller does not own |

### GET /vaults/v1/

**Response** `200` — array of vault objects the caller is a member of.

`?include=summary` adds a `summary` to each vault. Any other `include` is `400 invalid_input`. The
parameter puts the request in the per-user heavy limit. `features.vault_summary` announces it.

```json
"summary": {
  "note_count": 312,
  "file_count": 340,
  "content_bytes": 88080384,
  "last_change_at": "2026-12-29T13:02:11Z",
  "has_member_keys": true
}
```

- The numbers and `last_change_at` cover only the files the caller can read.
- `note_count`: live files ending in `.md` outside `.pitaya/`. `file_count`: every live file.
- `content_bytes`: size of the current versions, without history. Clients report the size of a file
  after a delta, so treat it as approximate.
- `last_change_at`: the latest change, deletions included, or `null` in an empty vault.
- `has_member_keys`: some member already holds the vault key. Always `true` in managed vaults. With
  `has_key: false`, `true` means the caller waits for a key grant, and `false` means nobody has created
  the key yet.

### GET /vaults/v1/{vaultID}/

**URL Params**: `vaultID` (uuid)

**Response** `200` (vault object)

**Errors**

| Status | Condition |
|--------|-----------|
| 403 | Vault access denied |
| 404 | Vault not found |

### PATCH /vaults/v1/{vaultID}/

Requires admin or owner. Every field is optional; omitted fields are unchanged.

**URL Params**: `vaultID` (uuid)

**Request**

```json
{
  "name": "string",
  "description": "string",
  "icon": "string",
  "allowed_email_domains": ["example.com", "@corp.example"],
  "allow_guests": true,
  "storage_quota_bytes": 10737418240
}
```

- `allowed_email_domains`: replaces the list; values are lower-cased, a leading `@` is stripped,
  duplicates removed. Existing members are not affected; new invites and accepts are checked.
- `allow_guests`: `false` blocks new guest invites for this vault.
- `storage_quota_bytes`: `null` clears the quota. Only accepted in multi-tenant mode
  (`PITAYA_TENANCY_MODE=multi`) and only from an instance admin.

**Response** `200` (vault object)

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | | Invalid domain, negative quota, or quota sent in single-tenant mode |
| 403 | `insufficient_role` | Requires admin or owner; quota requires instance admin |
| 404 | | Vault not found |

### DELETE /vaults/v1/{vaultID}/

**URL Params**: `vaultID` (uuid)

**Response** `204` (no body)

Blobs are queued for asynchronous deletion. Every member's open SSE and collab connections for the
vault are closed on every instance.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 403 | `insufficient_role` | Requires owner role |
| 404 | | Vault not found |

### GET /vaults/v1/{vaultID}/overview

Everything a vault settings screen needs in one call. Sections are filled according to the
caller's role.

**Response** `200`

```json
{
  "vault": { "...vault object" },
  "my_role": "owner|admin|editor|viewer|guest",
  "my_access": { "all": false, "base": "none|view|edit", "rules": [ { "path": "docs/", "level": "none|view|edit" } ] },
  "members": [ { "...member object" } ],
  "groups": [ { "...group object" } ],
  "access_rules": [ { "...access rule object" } ],
  "invites": [ { "...invite object" } ],
  "devices": [ { "id": "uuid", "user_id": "uuid", "device_name": "string", "device_type": "string", "last_seen_at": "RFC3339", "synced_at": "RFC3339 (omitted if never synced)" } ],
  "presence": [ { "user_id": "uuid", "file_path": "string", "can_write": true } ]
}
```

| Field | Present when |
|-------|--------------|
| `my_access` | Always; the caller's compiled access (see [Path access](#path-access)). `all: true` for owner/admin |
| `members`, `groups` | Caller can read members (viewer and above); otherwise `[]` |
| `devices` | Caller can read members. Admins and owners see every member device; other roles only see devices that have synced this vault |
| `access_rules` | Caller can manage members (admin, owner); omitted otherwise |
| `invites` | Caller can manage invites (admin, owner); pending, unexpired only |
| `presence` | Collab enabled; filtered to paths the caller can read |

---

## Vault Members

All endpoints require authentication.

### GET /vaults/v1/{vaultID}/members/

**URL Params**: `vaultID` (uuid)

**Response** `200`

```json
[
  {
    "vault_id": "uuid",
    "user_id": "uuid",
    "email": "string",
    "display_name": "string",
    "avatar_url": "string (omitted when unset)",
    "public_key": "<base64 X25519 key, omitted when unset>",
    "has_key": true,
    "role": "owner|admin|editor|viewer|guest",
    "joined_at": "2006-01-02T15:04:05Z"
  }
]
```

Requires viewer or above (guests cannot list members).

### PATCH /vaults/v1/{vaultID}/members/{userID}

**URL Params**: `vaultID` (uuid), `userID` (uuid)

**Request**

```json
{
  "role": "admin|editor|viewer"
}
```

`guest` and `owner` cannot be assigned here; guests are created through guest invites.

**Response** `200`

```json
{
  "status": "ok"
}
```

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | | Invalid role |
| 403 | `insufficient_role` | Insufficient permissions |
| 404 | | Vault or member not found |

### DELETE /vaults/v1/{vaultID}/members/{userID}

**URL Params**: `vaultID` (uuid), `userID` (uuid)

**Response** `204` (no body)

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 403 | `insufficient_role` | Insufficient permissions |
| 404 | | Vault or member not found |

A member can remove themselves (leave) unless they are the owner. Removal deletes the member's
group memberships, path access entries and vault key in the same transaction.

Role changes and removals invalidate cached access for the whole vault on every instance and emit
the `access_changed` SSE event.

### Path access

Access to paths is enforced by the server for every file operation (list, info, bulk, batch,
download, history, deltas, changes, SSE, collab, upload, delete, restore, rename) and shares.

- Levels: `none` < `view` < `edit`.
- Owner and admin always have `edit` everywhere; restrictions do not apply to them.
- Base level by role: editor `edit`, viewer `view`, guest `none`.
- A rule path ending in `/` covers that folder; any other path covers exactly that file. Leading
  `/` is stripped; paths containing `..` or `//` are rejected.
- A rule is `restricted` (only its entries grant access) or not (entries raise the inherited level).
- Entries grant `view` or `edit` to a member (`user`) or a group (`group`).
- Effective level of a path = level of the deepest rule covering it, compiled top-down: for each
  rule that is restricted or has an entry for the caller (directly or through a group), take the
  highest entry level; a restricted rule uses only that, a non-restricted rule uses the higher of
  that and the level inherited from its nearest covering rule (or the base level).
- File writes are decided by the effective level, so a viewer with an `edit` entry can write there.

Renaming a file moves its exact-file rule. When a file leaves a folder rule `R` (old = `R` + rest)
for a new folder `R'` (new = `R'` + rest) that has no rule and no live files yet, `R`'s rule and
entries are copied to `R'` so folder renames keep their restriction. Deleting a file deletes its
exact-file rule. Both happen inside the file transaction.

Every group, membership, rule, role or removal change invalidates cached access for the whole vault
on every instance and emits the `access_changed` SSE event.

### Groups

Group object:

```json
{ "id": "uuid", "name": "Finance", "member_ids": ["uuid"], "created_at": "RFC3339" }
```

| Method | Path | Access | Body |
|--------|------|--------|------|
| GET | `/vaults/v1/{vaultID}/groups` | viewer+ | — → `200` array of groups |
| POST | `/vaults/v1/{vaultID}/groups` | admin/owner | `{ "name", "member_ids" }` → `201` group |
| PATCH | `/vaults/v1/{vaultID}/groups/{groupID}` | admin/owner | `{ "name"?, "member_ids"? }` → `200` group |
| DELETE | `/vaults/v1/{vaultID}/groups/{groupID}` | admin/owner | — → `204`; deletes the group's entries |

Names are trimmed, 1–64 characters and unique per vault ignoring case (`409 group_name_taken`).
`member_ids` must be vault members (`400` otherwise); `PATCH` replaces the member list.

### Access rules

Access rule object:

```json
{
  "path": "finance/",
  "restricted": true,
  "entries": [ { "principal_type": "user|group", "principal_id": "uuid", "level": "view|edit" } ]
}
```

#### GET /vaults/v1/{vaultID}/access

Admin/owner. **Response** `200` — array of access rule objects ordered by path.

#### PUT /vaults/v1/{vaultID}/access

Admin/owner. Upserts the rule for `path` and replaces its entries.

**Request**: an access rule object.

**Response** `200` with the stored rule, or `204` when `restricted` is `false` and `entries` is
empty (the rule is deleted).

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | | Invalid path, level or principal; user is not a member or group is not in the vault |
| 403 | `insufficient_role` | Requires admin or owner |

---

## Vault Invites

All endpoints require authentication.

### Invite object

```json
{
  "id": "uuid",
  "vault_id": "uuid",
  "vault_name": "string",
  "inviter_id": "uuid",
  "inviter_name": "string (omitted when unknown)",
  "invitee_email": "string",
  "role": "admin|editor|viewer|guest",
  "grants": [ { "path": "projects/alpha/", "can_write": true } ],
  "encrypted_vault_key": "base64 string (omitted when absent)",
  "accepted": false,
  "invite_token": "string (create response only)",
  "invite_url": "string (create response only)",
  "expires_at": "2006-01-02T15:04:05Z",
  "created_at": "2006-01-02T15:04:05Z"
}
```

`grants` is only present for guest invites. Invites expire after 7 days. A vault holds at most one
pending invite per email address.

**Email trust.** An invite is addressed to an email, but only a link (token) proves possession of
it. How the server treats the email itself depends on the mail driver:

| `PITAYA_MAIL_DRIVER` | Email-addressed invites (`GET /vaults/v1/invites`, accept by `invite_id`) | Vaults with `allowed_email_domains` |
|----------------------|------------------------------------|-------------------------------------|
| `none` | Off: the list is `[]` and accept by `invite_id` returns `404 feature_disabled`. Only the invite link works | Domain checked against the account email |
| `log`, `smtp`, `resend` | Require a verified email (`403 email_not_verified`; the list is `[]` until verified) | Accept requires a verified email (`403 email_not_verified`) |

`features.email_invites` in capabilities reports which mode is active.

### POST /vaults/v1/{vaultID}/invites/

Requires admin or owner. Admins can only invite roles below their own.

**URL Params**: `vaultID` (uuid)

**Request**

```json
{
  "id": "uuid, optional (idempotency)",
  "invitee_email": "string",
  "role": "admin|editor|viewer|guest",
  "grants": [ { "path": "projects/alpha/", "can_write": true } ],
  "encrypted_vault_key": "base64 string, optional"
}
```

`grants` is required (1–100) for `guest` and rejected for every other role; same path rules as
[Path access](#path-access). On accept each grant becomes a `user` entry (`can_write` → `edit`,
otherwise `view`) on a non-restricted rule for that path.

**Response** `201` (invite object with `invite_token` and `invite_url`, returned only here). When
mail is enabled the invitee also receives an email with the same link. Replaying an existing `id`
rotates the token (see [Idempotent creates](#idempotent-creates)).

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Invalid email, role, grants or non-base64 encrypted_vault_key |
| 403 | `insufficient_role` | Requires admin or owner, or role not below the inviter's |
| 403 | `domain_not_allowed` | Invitee email domain not in `allowed_email_domains` |
| 403 | `limit_reached` | Vault already has `PITAYA_TENANCY_MAX_PENDING_INVITES_PER_VAULT` pending invites |
| 404 | `feature_disabled` | Guest invite while guests are disabled on the server or `allow_guests` is `false` |
| 409 | `already_exists` | User already a member, pending invite exists for that email, or `id` conflict |

### GET /vaults/v1/{vaultID}/invites/

Requires admin or owner. Returns the vault invites that are neither accepted nor expired, oldest
first, without `encrypted_vault_key`, `invite_token` or `invite_url`.

**URL Params**: `vaultID` (uuid)

**Response** `200` — array of invite objects.

### DELETE /vaults/v1/{vaultID}/invites/{inviteID}

**URL Params**: `vaultID` (uuid), `inviteID` (uuid)

**Response** `204` (no body)

### GET /vaults/v1/invites

Returns pending, unexpired invites for the authenticated user's email, with `inviter_name` and
`encrypted_vault_key`. Returns `[]` when mail is disabled or the caller's email is not verified
(see [Email trust](#invite-object)).

**Response** `200` — array of invite objects.

### POST /vaults/v1/invites/accept

**Request** — either field:

```json
{ "token": "string" }
```

```json
{ "invite_id": "uuid" }
```

`token` works for any account; `invite_id` requires the caller's email to match the invite and the
email trust rules above.

**Response** `200` — vault object (`role` from the invite) plus `encrypted_vault_key` when the invite
carried one. Emits `member_joined`.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Invalid `invite_id` |
| 403 | `vault_access_denied` | `invite_id` belongs to another email |
| 403 | `email_not_verified` | Mail enabled and the caller's email is unverified (`invite_id`, or a vault with `allowed_email_domains`) |
| 403 | `domain_not_allowed` | Caller's email domain not allowed in the vault |
| 404 | `not_found` | Invite not found |
| 404 | `feature_disabled` | `invite_id` while mail is disabled, or guest invite while guests are off |
| 409 | `already_exists` | Invite already used, or caller already a member |
| 410 | `invite_expired` | Invite has expired |

---

## Teams

A team groups people and vaults. Joining a team does not open every team vault. Team roles are
`owner`, `admin` and `member`. Owner and admin invite people, remove members and create team vaults.
A team member only sees the team vaults they also belong to as a vault member. Owner and admin can
list every vault of the team so they can assign members.

| Route | Description |
|-------|-------------|
| `POST /teams/v1/` | `{ "name" }` creates a team; the caller becomes `owner` |
| `GET /teams/v1/` | Teams the caller belongs to |
| `GET /teams/v1/{teamID}/` | Team object |
| `PATCH /teams/v1/{teamID}/` | `{ "name" }`; owner or admin |
| `PUT /teams/v1/{teamID}/image` | Upload a JPEG, PNG, GIF or WebP image. Owner or admin. The stored JPEG counts toward the team owner's plan storage |
| `DELETE /teams/v1/{teamID}/image` | Remove the team image and free its bytes |
| `GET /team-images/v1/{teamID}/{file}` | Public immutable team image |
| `DELETE /teams/v1/{teamID}/` | Owner only. Team vaults become personal (`team_id` null) |
| `GET /teams/v1/{teamID}/members/` | Team members |
| `PATCH /teams/v1/{teamID}/members/{userID}` | `{ "role": "admin"|"member" }`; owner only |
| `DELETE /teams/v1/{teamID}/members/{userID}` | Remove a member or leave. The owner cannot leave. Leaving removes the person from that team's vaults |
| `GET /teams/v1/{teamID}/vaults/` | Team vaults visible to the caller: `[{ id, name, owner_id, encryption_mode, role?, member_count, has_key, storage_used_bytes }]`. `role` and `has_key` are the caller's. `?include=members` (owner and admins, else `403`) adds `members: [{ user_id, email, display_name, avatar_url?, role, has_key, joined_at }]` |
| `POST /teams/v1/{teamID}/vaults/{vaultID}/members` | `{ "user_id", "role" }` adds a team member to the vault as `admin`, `editor`, `viewer` or `guest`. `403 domain_not_allowed` when the vault refuses the account's email domain |
| `PATCH /teams/v1/{teamID}/vaults/{vaultID}/members/{userID}` | `{ "role" }`, same roles. Owner and admins of the team |
| `DELETE /teams/v1/{teamID}/vaults/{vaultID}/members/{userID}` | Remove someone from the vault; they stay in the team. Owner and admins of the team |
| `POST /teams/v1/{teamID}/invites/` | `{ "id"?, "invitee_email", "role"?, "vaults"?: [{ "vault_id", "role" }] }`; see below |
| `GET /teams/v1/{teamID}/invites/` | Pending team invites |
| `DELETE /teams/v1/{teamID}/invites/{inviteID}` | Delete a team invite |
| `GET /teams/v1/invites` | Pending team invites for the caller's email. `[]` when mail is off or the email is not verified |
| `POST /teams/v1/invites/accept` | `{ "token" }` (any account) or `{ "invite_id" }` |
| `POST /teams/v1/invites/decline` | `{ "token" }` or `{ "invite_id" }`; `204`. Deletes the invite and emails the inviter |
| `GET /team-invites/v1/{token}` | Public preview: `{ team_name, team_image_url?, inviter_name, role, member_count, expires_at, vaults: [{ name, role }] }`; `404`, `409` (used) or `410` (expired) |
| `GET /team-invite/{token}` | Public landing page that opens `pitaya://team-invite/{token}?server={public URL}`, with help when the app does not open |
| `POST /team-invite/{token}/decline` | Form post from the landing page |

`invite_url` points to the landing page. Accepting or declining by `invite_id` follows the vault invite
rules: the account email must match the invite and be verified (`403 email_not_verified`), and servers
without mail only take the token (`404 feature_disabled`). `features.teams` in
[capabilities](#get-metav1capabilities) announces teams.

`vaults` opens up to 100 team vaults on accept, as `admin`, `editor` or `viewer`. Invite responses carry
`vaults: [{ vault_id, name, role, encryption_mode }]`. A vault outside the team is `404`, and one whose
`allowed_email_domains` refuse the invitee is `403 domain_not_allowed`. On accept, the
vaults that left the team, that refuse the account's email, or that the person already opens are skipped,
and none is opened when the inviter no longer manages the team. With mail on, a vault that has
`allowed_email_domains` needs a verified email, as in vault invites: accepting answers
`403 email_not_verified` and the invite stays pending. In an `e2e` vault the person
joins without a key and shows up in `keys/pending`. Retrying with the same `id` needs the same `vaults`,
otherwise `409 already_exists`. `features.team_invite_vaults` announces this.

The team owner and admins manage who opens every team vault, even one they do not open themselves. Nobody
changes or removes the vault's owner, and an admin cannot change or remove the team owner or another admin
(`403 insufficient_role`). `features.team_vault_members` announces these routes.

Accepting a vault invite for a team vault also adds the person to the team as `member`.
Vault roles, groups and path rules keep the same meaning inside a team vault.

## Vault Encryption

Each vault chooses `encryption_mode` at creation: `e2e` or `managed`. The mode does not change later.
`GET` and `POST /sync/v1/vaults/{vaultID}/encryption` are gone.

In `e2e`, the vault key stays sealed per member in `vault_keys`. See [Vault keys](#vault-keys).

In `managed`, the server generates the vault key, stores it wrapped with `PITAYA_VAULT_KEY_SECRET`,
and returns the raw key from `GET /vaults/v1/{vaultID}/keys/me` to an authenticated member.
Accepting an invite or being added by the team is enough. `keys/pending`, `PUT /keys/me` and
`PUT /keys/{userID}` return `400` on a managed vault. Managed creation rejects `encrypted_vault_key`.

---

## File Sync

All endpoints require authentication. When subscriptions are enabled, writes count against the
vault owner's plan storage ceiling. Base path:
`/sync/v1/vaults/{vaultID}`. Callers only see paths they can `view` and modify paths they can
`edit` (see [Path access](#path-access)); anything else returns `403 insufficient_role` (or is
omitted from list-style responses).

### File info object

```json
{
  "vault_id": "uuid",
  "file_path": "string",
  "version": 1,
  "snapshot_id": "uuid (snapshot upload response only)",
  "checksum": "string",
  "size_bytes": 1024,
  "content_type": "string",
  "deleted": false,
  "needs_snapshot": true,
  "last_modified_by": "uuid",
  "last_device_id": "uuid",
  "created_by": "uuid (original author, omitted when unknown)",
  "updated_at": "2006-01-02T15:04:05Z07:00",
  "created_at": "2006-01-02T15:04:05Z07:00"
}
```

`needs_snapshot` is only present (and `true`) on delta upload responses.

### POST /sync/v1/vaults/{vaultID}/files

Upload an encrypted file snapshot.

**URL Params**: `vaultID` (uuid)

**Headers**

| Header | Required | Description |
|--------|----------|-------------|
| Content-Type | No | Should be `application/octet-stream` |
| X-File-Path | Yes | Vault-relative file path |
| X-File-Path-Encoding | No | Set to `uri` when `X-File-Path` is percent-encoded (required for non-ASCII paths) |
| X-Base-Version | No | Expected current version; a mismatch returns `409 conflict` without storing the upload |
| X-Local-Hash | No | Client-computed checksum |
| X-Checksum | No | Alias for `X-Local-Hash`, used when `X-Local-Hash` is absent |
| X-Content-Type | No | Original content type (defaults to `application/octet-stream`) |
| Content-Length | Yes | Size in bytes; chunked uploads without it are rejected with `411` |

**Body**: Raw binary (encrypted file content)

**Response** `201` (file info object, including `snapshot_id`)

**Deduplication**: If the checksum matches the current, non-deleted version, no new snapshot is
created and the response is `200` with the existing file info, so retries are idempotent.
Uploading identical content to a deleted file creates a new version and restores it.

If the outcome of the metadata commit is unknown (for example the database connection drops
during commit), the uploaded blob is kept rather than deleted, so a commit that did succeed never
points at a missing object.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Missing or invalid X-File-Path / X-Base-Version |
| 403 | `insufficient_role` | No `edit` access to the path |
| 409 | `conflict` | X-Base-Version mismatch or concurrent upload won the version |
| 411 | `length_required` | Missing `Content-Length` |
| 413 | `file_too_large` | Body above `limits.max_upload_bytes` or file above `limits.max_file_size` |
| 413 / 429 | `upload_budget_exceeded` | Hourly upload byte budget (see [Abuse protection](#abuse-protection)) |
| 503 | `server_busy` | Too many concurrent uploads |
| 507 | `quota_exceeded` | Vault storage quota would be exceeded (multi-tenant mode) |

### GET /sync/v1/vaults/{vaultID}/files

Download an encrypted file snapshot.

**URL Params**: `vaultID` (uuid)

**Query Params**

| Param | Required | Description |
|-------|----------|-------------|
| path | Yes | Vault-relative file path |
| version | No | Specific version (default: latest) |

Without `version` the latest snapshot is served and `X-File-Version` is the file's current version
(it can be ahead of the snapshot when deltas follow it). With `version` the server serves the
newest snapshot at or before that version and both `X-File-Version` and `X-Snapshot-Version`
report the served snapshot's version.

**Request Headers**

| Header | Description |
|--------|-------------|
| If-None-Match | `ETag` of a previous download |

**Response** `200`

Body: Raw binary (encrypted file content)

**Response Headers**

| Header | Description |
|--------|-------------|
| Content-Type | `application/octet-stream` |
| X-File-Path | File path |
| X-File-Path-Encoded | Percent-encoded file path, safe for non-ASCII names |
| X-File-Version | Version number (see above) |
| X-Snapshot-Version | Version of the served snapshot |
| X-Checksum | File checksum |
| X-Size-Bytes | File size |
| X-Created-By | User UUID who created this version |
| X-Author-Device-ID | Device UUID that created this snapshot |
| X-Device-ID | Same as `X-Author-Device-ID` (kept for older clients) |
| X-Snapshot-ID | Snapshot UUID |
| ETag | `"<snapshot id>"` |
| Cache-Control | `private, max-age=31536000, immutable` with `version`, `private, no-cache` for latest |

**Response** `304` when `If-None-Match` equals the snapshot's `ETag` (same headers, no body).

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Missing path param |
| 403 | `vault_access_denied` / `insufficient_role` | Vault access denied or no `view` access to the path |
| 404 | `not_found` | File not found, or the latest version of a deleted file |

### POST /sync/v1/vaults/{vaultID}/files/batch

Download many snapshots in one streamed response.

**Request**

```json
{
  "items": [
    { "path": "notes/a.md", "version": 0 },
    { "path": "notes/b.md", "version": 3 }
  ]
}
```

`version: 0` means latest. Limits: 1–200 items and 64 MB total snapshot size
(`limits.batch_max_items` / `limits.batch_max_bytes` in capabilities). Each user can run one batch
at a time (`PITAYA_PROTECTION_MAX_CONCURRENT_BATCHES_PER_USER`, `503 server_busy` otherwise), and
the server reads at most 16 MiB of snapshot data ahead of what it has written.

**Response** `200`, `Content-Type: application/vnd.pitaya.batch`, `X-Batch-Count: <items>`.
The body is one frame per requested item, in request order:

| Field | Type |
|-------|------|
| header length | u32, big-endian |
| header | JSON, `header length` bytes |
| body length | u64, big-endian |
| body | raw encrypted snapshot, `body length` bytes (0 when status is not `ok`) |

Frame header:

```json
{
  "path": "notes/a.md",
  "version": 4,
  "status": "ok|not_found|forbidden|error",
  "snapshot_id": "uuid",
  "checksum": "string",
  "size_bytes": 1024,
  "created_by": "uuid",
  "created_at": "RFC3339"
}
```

`snapshot_id`, `checksum`, `created_by` and `created_at` are only set when `status` is `ok`;
`version` is then the resolved version. `forbidden` marks paths the caller cannot view.

**Errors** (before streaming starts)

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Empty or more than 200 items, empty path, or negative version |
| 403 | `vault_access_denied` | Vault access denied |
| 413 | `file_too_large` | Total size above 64 MB |
| 503 | `server_busy` | Another batch of the same user is running |

### DELETE /sync/v1/vaults/{vaultID}/files

**URL Params**: `vaultID` (uuid)

**Query Params**

| Param | Required |
|-------|----------|
| path | Yes |

**Response** `204` (no body)

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 403 | `insufficient_role` | No `edit` access to the path |
| 404 | | File not found |

### POST /sync/v1/vaults/{vaultID}/files/restore

Undeletes a file: bumps its version, keeps the latest snapshot as content and emits
`file_created`. Same permissions as delete.

**Query Params**: `path` (required)

**Response** `200` `{"status":"ok"}`. `400` when the file is not deleted, `404` when it has no
snapshot or its content was purged.

### POST /sync/v1/vaults/{vaultID}/files/deltas

Upload an encrypted delta.

**URL Params**: `vaultID` (uuid)

**Request**

```json
{
  "file_path": "string",
  "base_version": 1,
  "checksum": "string",
  "size_bytes": 512,
  "encrypted_data": "base64 string"
}
```

**Response** `201` (file info object, may include `needs_snapshot: true`)

The `needs_snapshot` field is only present (and `true`) when the server determines the client should upload a full snapshot. This is triggered by either:

- **Delta count threshold**: More than N consecutive deltas since the last snapshot (default: 10, configurable via `PITAYA_SYNC_MAX_DELTAS_BEFORE_SNAPSHOT`)
- **Delta size ratio**: Accumulated delta bytes since last snapshot exceed a ratio of the last snapshot size (default: 0.5, configurable via `PITAYA_SYNC_MAX_DELTA_SIZE_RATIO`)

When the client uploads a new snapshot, the server automatically cleans up old deltas that precede the new snapshot version and releases their bytes from the vault's storage usage. Setting either threshold to 0 disables that check.

**Retries**: resending a delta that was already applied (same `base_version`, `checksum` and
device, and the file is now at `base_version + 1`) returns the current file info instead of
`409`.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Invalid input or non-base64 encrypted_data |
| 403 | `insufficient_role` | No `edit` access to the path |
| 409 | `conflict` | Version conflict (base_version mismatch) or the file is deleted |
| 413 | `delta_too_large` | Delta above `limits.max_delta_bytes`; upload a snapshot instead |
| 413 | `payload_too_large` | Request body above `limits.max_json_body_bytes` |
| 507 | `quota_exceeded` | Vault storage quota would be exceeded (multi-tenant mode) |

### GET /sync/v1/vaults/{vaultID}/files/deltas

Download deltas since a version.

**URL Params**: `vaultID` (uuid)

**Query Params**

| Param | Required | Description |
|-------|----------|-------------|
| path | Yes | File path |
| since_version | No | Return deltas whose `base_version` is at least this value (default: 0) |
| limit | No | Page size; `0` or omitted uses 200, values above 200 are capped |

**Response** `200`, ordered by `base_version`. When more deltas remain, the `X-Next-Cursor` header
carries the `since_version` for the next page.

```json
[
  {
    "id": "uuid",
    "file_path": "string",
    "base_version": 1,
    "target_version": 2,
    "encrypted_delta": "base64 string",
    "size_bytes": 512,
    "created_by": "uuid",
    "device_id": "uuid",
    "created_at": "2006-01-02T15:04:05Z07:00"
  }
]
```

### POST /sync/v1/vaults/{vaultID}/files/rename

**URL Params**: `vaultID` (uuid)

**Request**

```json
{
  "old_path": "string",
  "new_path": "string",
  "base_version": 3
}
```

`base_version` is optional, and required with an agent token.

**Response** `200` (file info object of the renamed file)

The caller needs `edit` access on both paths. Both paths are locked in sorted order, so
concurrent renames cannot deadlock; transactions that still hit a deadlock or serialization
failure are retried by the server.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Missing old_path or new_path |
| 403 | `insufficient_role` | Viewer, or guest without write access to both paths |
| 404 | `not_found` | Source file not found |
| 409 | `path_exists` | Target path already exists |
| 409 | `conflict` | `base_version` is not the current version |

### POST /sync/v1/vaults/{vaultID}/files/bulk

Fetch metadata for multiple files in a single request. Missing files and paths the caller cannot
view are silently omitted.

**URL Params**: `vaultID` (uuid)

**Request**

```json
{
  "file_paths": ["notes/hello.md", "notes/world.md"]
}
```

Up to 1000 paths.

**Response** `200` — array of file info objects.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | | Invalid request body or more than 1000 paths |
| 403 | | Not a vault member |

### GET /sync/v1/vaults/{vaultID}/files/info

**URL Params**: `vaultID` (uuid)

**Query Params**

| Param | Required |
|-------|----------|
| path | Yes |

**Response** `200` (file info object)

### GET /sync/v1/vaults/{vaultID}/state

Cheap authenticated probe that answers whether the caller's view of the vault is unchanged.
Requires `PermFileRead`. Limited to paths the caller can view, including deleted files.

**URL Params**: `vaultID` (uuid)

**Response** `200`

```json
{
  "vault_id": "uuid",
  "latest_event_id": 4821,
  "file_count": 120,
  "state_hash": "hex"
}
```

| Field | Description |
|-------|-------------|
| latest_event_id | Latest sync event id of the vault (same idea as `X-Latest-Event-ID` on list) |
| file_count | Number of readable `file_latest` rows included in the hash, including deleted files |
| state_hash | Lowercase hex SHA-256 of the canonical encoding below |

The response never includes file paths or checksums.

**Canonical `state_hash` encoding**

1. Start with the UTF-8 prefix `pitaya-vault-state-v1\n`.
2. Take every `file_latest` row the caller can read, including deleted files, sorted by `file_path` ascending (byte order).
3. For each row append: `file_path`, a NUL byte, decimal `current_version`, a NUL byte, `checksum`, a NUL byte, `1` if deleted or `0` otherwise, then a newline.
4. SHA-256 the bytes and encode as lowercase hex.

An empty vault (or a caller who can read no files) hashes only the prefix, with `file_count: 0`.
Two callers with different path-access scopes can get different hashes. Clients may treat
`state_hash` as opaque and compare it, or recompute it from local metadata.

**Client flow.** If the local cursor equals `latest_event_id` **and** the local state hash equals
`state_hash`, skip a full list. If the cursor expired (`410 cursor_expired` or an SSE `reset`) or
the hash differs, fall back to `GET /files/list` and the existing reconcile path.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Invalid vault id |
| 403 | `vault_access_denied` | Vault access denied |

### GET /sync/v1/vaults/{vaultID}/files/list

Lists current files ordered by path, limited to paths the caller can view.

**URL Params**: `vaultID` (uuid)

**Query Params**

| Param | Required | Description |
|-------|----------|-------------|
| include_deleted | No | `true` to include deleted files |
| limit | No | Page size; `0` or omitted uses 1000, values above 5000 are capped |
| cursor | No | Value of `X-Next-Cursor` from the previous page |

**Request Headers**

| Header | Description |
|--------|-------------|
| If-None-Match | `ETag` of a previous first-page response |

**Response** `200` — array of file info objects.

**Response Headers**

| Header | Description |
|--------|-------------|
| X-Latest-Event-ID | Latest sync event id of the vault when the list was read; use it as `since` for `/changes` or `Last-Event-ID` for SSE |
| X-Next-Cursor | Present when more pages exist |
| ETag | Weak ETag (first page only), derived from the latest event id, `include_deleted` and `limit` |

**Response** `304` — first page only, when `If-None-Match` equals the current `ETag`; carries
`ETag` and `X-Latest-Event-ID`.

### GET /sync/v1/vaults/{vaultID}/files/history

Up to 200 most recent snapshots of a file.

**URL Params**: `vaultID` (uuid)

**Query Params**

| Param | Required |
|-------|----------|
| path | Yes |

**Response** `200`

```json
[
  {
    "snapshot_id": "uuid",
    "version": 1,
    "size_bytes": 1024,
    "checksum": "string",
    "author_id": "uuid",
    "author_name": "string",
    "author_avatar_url": "string (omitted when unset)",
    "device_id": "uuid",
    "device_name": "string",
    "created_at": "2006-01-02T15:04:05Z07:00",
    "purged": true
  }
]
```

`author_deleted: true` appears only when the author deleted the account. `author_name` is then `Deleted account`, in
English, for apps that do not read the field.

`purged` appears only on a version whose content was removed by a history cleanup. The entry stays, so
version numbers have no gaps, with `size_bytes` 0. Downloading it answers `404`; an older version is
never served in its place. File info and lists carry the same field on a deleted file that can no
longer be restored.

### GET /sync/v1/vaults/{vaultID}/history/usage

What a cleanup would free. Owner only. `features.history_cleanup` announces it.

**Response** `200`

```json
{
  "old_versions": { "count": 12, "bytes": 48000 },
  "deleted_files": { "count": 3, "bytes": 9000 },
  "reclaimable_bytes": 57000,
  "as_of": "2006-01-02T15:04:05.999999999Z"
}
```

`old_versions` counts versions of live files older than their last full version. `deleted_files`
counts deleted files that still have content, live editing included. Live editing data is not part of
the vault storage, so such a file can count with 0 bytes.

### POST /sync/v1/vaults/{vaultID}/history/purge

Removes that content for good. Owner only. It cannot be undone.

**Request** `{"before": "as_of of the usage response"}`. Required RFC3339 time; a later one counts as now.

**Response** `200` `{"freed_bytes": 57000, "has_more": false}`. Each call handles up to 200 files.
Repeat it with the same `before` while `has_more` is true.

- A live file keeps its last full version uploaded up to `before` and everything after it. The content
  of the full versions below that one goes. The cleanup removes no delta of a live file: the deltas
  below a full version are already dropped when that version is uploaded.
- A file deleted up to `before` loses the content of all its versions and can no longer be restored.
  Live editing data left under its path goes too, unless someone typed there after `before`: that
  waits for the next cleanup. Its entry stays marked as deleted, so devices that were offline still
  learn about the deletion. A delta on top of it answers `409`; uploading a full version works and
  continues the version numbers.
- Published links and templates are not touched. No sync event is emitted.

| Status | Code | Condition |
|--------|------|-----------|
| 400 | | `before` is missing or not RFC3339 |
| 403 | `insufficient_role` | The caller is not the owner |

### GET /sync/v1/vaults/{vaultID}/changes

Polling fallback for sync. Returns sync events since a given event ID, limited to paths the caller
can view.

**URL Params**: `vaultID` (uuid)

**Query Params**

| Param | Required | Description |
|-------|----------|-------------|
| since | No | Return events after this event ID (int64) |
| limit | No | Max events to return (default 100; values above 1000 are clamped to 1000) |

**Response Headers**

| Header | Description |
|--------|-------------|
| X-Has-More | `true` when the page is full and more events may follow |
| X-Next-Cursor | ID of the last returned event; pass it as `since` for the next page (absent when the page is empty) |

**Response** `200`

```json
[
  {
    "id": 1,
    "vault_id": "uuid",
    "event_type": "file_created|file_updated|file_deleted|file_renamed",
    "file_path": "string",
    "version": 1,
    "actor_id": "uuid",
    "device_id": "uuid",
    "metadata": {},
    "created_at": "2006-01-02T15:04:05Z07:00"
  }
]
```

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 400 | `invalid_input` | Invalid `since` or `limit` |
| 403 | `vault_access_denied` | Vault access denied |
| 410 | `cursor_expired` | `since` is older than the retained history (`PITAYA_SYNC_EVENT_RETENTION`); run a full resync from `GET /files/list` and continue from its `X-Latest-Event-ID` |

### PUT /sync/v1/vaults/{vaultID}/cursor

Stores the calling device's sync position for this vault (shown in the overviews).

**Request**

```json
{ "last_event_id": 42 }
```

**Response** `204`

**Errors**

| Status | Condition |
|--------|-----------|
| 400 | Negative `last_event_id` |
| 403 | Vault access denied |

---

## Shared notes (public links)

Requires `public_links` in `PITAYA_FEATURES` (on by default); otherwise these routes answer
`404 {"code":"feature_disabled"}`. Links are end-to-end encrypted: the client encrypts the note
with a random 32-byte link key `K`, uploads only ciphertext, and puts `K` in the URL fragment
(`https://host/s/{id}#k=<base64url K>`), which browsers never send to the server.

- One link per note. Creating, publishing, changing expiry and revoking need `editor`, `admin` or
  `owner` (guests and viewers get `403 insufficient_role`).
- The vault setting `allow_public_links` (PATCH `/vaults/v1/{id}/`) blocks new links with
  `403 public_links_disabled` and makes existing links answer `404` until it is turned back on.
- Deleting a note revokes its link; renaming keeps it on the new path. Expired links are removed by
  the hourly cleaner and count toward vault storage while they exist.

**Share object**

```json
{
  "id": "22-char base64url",
  "vault_id": "uuid",
  "file_path": "notes/plan.md",
  "url": "https://sync.example.com/s/{id}",
  "wrapped_key": "base64 AES-256-GCM(VEK, K): nonce(12) | ciphertext(32) | tag(16)",
  "revision": 3,
  "size_bytes": 2048,
  "expires_at": "RFC3339 | null",
  "created_by": "uuid",
  "created_at": "RFC3339",
  "updated_at": "RFC3339"
}
```

`wrapped_key` lets any member holding the vault key (VEK) recover `K` to rebuild the link or
republish new content; the server cannot unwrap it.

### GET /sync/v1/vaults/{vaultID}/shares/

Lists the vault's shared notes visible to the caller (only paths the caller can view).

### POST /sync/v1/vaults/{vaultID}/shares/

`{"file_path": "notes/plan.md", "wrapped_key": "base64", "expires_at": "RFC3339 | null"}` →
`201` share. If the note is already shared, returns `200` with the existing share. `404` when the
note does not exist or is deleted; `400` for a malformed key or an expiry in the past.

### PUT /sync/v1/vaults/{vaultID}/shares/{shareID}/content

Body: the encrypted bundle (`application/octet-stream`, `Content-Length` required, max
`PITAYA_SYNC_MAX_FILE_SIZE`). Increments `revision` and returns the share. `507 quota_exceeded`
when the vault quota would be exceeded (multi-tenant mode).

Bundle plaintext (before encryption) is gzip-compressed JSON:
`{"v":1,"title":"...","markdown":"...","html":"<sanitized html>","attachments":[{"path":"img.png","type":"image/png","data":"base64"}]}`;
`html` references attachments as `src="pitaya-attachment:<index>"`. Ciphertext layout:
`nonce(12) | AES-256-GCM ciphertext | tag(16)`.

### PATCH /sync/v1/vaults/{vaultID}/shares/{shareID}

`{"expires_at": "RFC3339 | null"}` → share.

### DELETE /sync/v1/vaults/{vaultID}/shares/{shareID}

`204`. The link stops working immediately; its blob is deleted by the blob janitor.

### GET /share/v1/{shareID} (public)

Returns the ciphertext. Headers: `ETag: "r<revision>"`, `X-Share-Revision`,
`Cache-Control: no-cache`; `If-None-Match` → `304`. `404` when the link is unknown, revoked,
expired, unpublished, or disabled by the vault.

### GET /s/{shareID} (public)

Static viewer page (`script-src 'self'`, no inline scripts, `frame-ancestors 'none'`). It fetches
the ciphertext, decrypts with WebCrypto using the fragment key, decompresses with
`DecompressionStream`, and renders the HTML inside an iframe sandboxed without script permission.
Images come only from the bundle as `data:` URLs. The bundle is
`{ v: 1, title, markdown, html, attachments, author?, tags? }`; the page shows the author, the
share's last update, read time, tags, a table of contents from `h2` headings, a light/dark toggle
and a copy-link button.

---

## Templates

Users share note and database templates with a group in the vault (`team`), with anyone holding
a link (`link`) or in the public Marketplace (`market`). Only the template structure is shared, as
an opaque `payload` (base64 in JSON, max 1 MiB decoded, else `413`).

- `team` payloads must be encrypted client-side with the vault key (`"encrypted": true`); `link`
  and `market` payloads must be plaintext (`"encrypted": false`). A mismatch is `400`.
- `group_id` is only valid for `team` (a group of this vault, else `400`); `null` means every vault
  member. Deleting the group sets it back to `null`.
- `link` and `market` need the vault setting `allow_public_links` (`403 public_links_disabled`);
  turning it off makes their public routes answer `404`.
- `team` and `link` are `published` immediately. `market` starts as `pending_review` and is
  checked right after the write (and by the hourly cleaner for leftovers): the payload must be
  `{"format":1,"kind":"note"|"database","files":[{"path":"...","content":"..."}]}` with no other
  fields, `kind` equal to the template kind, 1–200 files, unique relative paths (no leading `/`,
  no `\`, no `:`, no empty, `.` or `..` segments) ending in `.md` or `.json`. It becomes
  `published` or `rejected` with a `review_note`.
- Listing and reading need a vault role with read access (`viewer` and above; guests get `403`).
  Creating needs `editor`, `admin` or `owner`. A caller sees `team` templates for everyone or for
  a group they belong to, plus all templates they own; vault `admin`/`owner` see every template.
- Only the template owner (still `editor` or above) or a vault `admin`/`owner` can update it; the
  owner (any role) or a vault `admin`/`owner` can delete it. Others get `403 insufficient_role`,
  or `404` when the template is not visible to them.

**Template object**

```json
{
  "id": "uuid",
  "vault_id": "uuid",
  "kind": "note | database",
  "audience": "team | link | market",
  "group_id": "uuid | null",
  "group_name": "Design | null",
  "owner_id": "uuid | null",
  "owner_name": "Ana",
  "name": "Weekly review",
  "description": "",
  "include_samples": false,
  "encrypted": true,
  "version": 1,
  "file_count": 0,
  "status": "published | pending_review | rejected",
  "review_note": "",
  "slug": "12-char base64url",
  "url": "/t/{slug} | null",
  "created_at": "RFC3339",
  "updated_at": "RFC3339"
}
```

`url` is a relative path, set only for `link` and `market`. `file_count` is known only for
plaintext payloads (`0` for `team`, set by the review for `market`).

**Public template object**

```json
{
  "slug": "12-char base64url",
  "kind": "note | database",
  "name": "Weekly review",
  "description": "",
  "owner_name": "Ana",
  "version": 2,
  "updated_at": "RFC3339",
  "file_count": 3
}
```

### GET /sync/v1/vaults/{vaultID}/templates/

Array of template objects visible to the caller, newest first.

### POST /sync/v1/vaults/{vaultID}/templates/

```json
{
  "kind": "note",
  "audience": "team",
  "group_id": "uuid | null",
  "name": "Weekly review",
  "description": "optional",
  "include_samples": false,
  "payload": "base64",
  "encrypted": true
}
```

`201` template. `name` is 1–120 characters, `description` up to 2000.

### GET /sync/v1/vaults/{vaultID}/templates/{templateID}/payload

`{"payload": "base64", "encrypted": true, "version": 1}`.

### PUT /sync/v1/vaults/{vaultID}/templates/{templateID}/payload

`{"payload": "base64", "encrypted": false}` → template. Increments `version`; a `market` template
goes back to `pending_review` and is checked again.

### PATCH /sync/v1/vaults/{vaultID}/templates/{templateID}

Any subset of `{"audience", "group_id", "name", "description", "include_samples"}` → template.
`"group_id": null` clears the group; omitting it keeps the current one. Moving between `team` and
`link`/`market` changes the required encryption, so the same request must also carry
`"payload"` and `"encrypted"` (both or neither); this increments `version`. Switching to `market`
triggers the review; switching to `team`/`link` publishes immediately.

### DELETE /sync/v1/vaults/{vaultID}/templates/{templateID}

`204`.

### GET /template/v1/market (public)

Query: `kind=note|database` (optional, `400` otherwise), `q` (optional, case-insensitive match on
name and description). Array of public template objects for published `market` templates, newest
first, at most 100. Gated by the `public_links` feature.

### GET /template/v1/{slug} (public)

`{"template": <public template object>, "payload": "base64"}` for a `link` template or a published
`market` template. `team`, pending and rejected templates answer `404`. Gated by the
`public_links` feature.

---

## SSE (Server-Sent Events)

### GET /sync/v1/vaults/{vaultID}/events

Requires authentication. Long-lived streaming connection.

**URL Params**: `vaultID` (uuid)

**Request Headers**

| Header | Required | Description |
|--------|----------|-------------|
| Last-Event-ID | No | Resume from this event ID for replay |

**Response**: `200` with `Content-Type: text/event-stream`. The first frame is `retry: 5000`, so
browsers' `EventSource` waits 5 seconds before reconnecting.

**Event Types**

`file_created`

```
id: 1
event: file_created
data: {"vault_uuid":"uuid","file_path":"notes/hello.md","version":1,"actor_id":"uuid","device_id":"uuid"}
```

`file_updated`

```
id: 2
event: file_updated
data: {"vault_uuid":"uuid","file_path":"notes/hello.md","version":2,"actor_id":"uuid","device_id":"uuid"}
```

`file_deleted`

```
id: 3
event: file_deleted
data: {"vault_uuid":"uuid","file_path":"notes/hello.md","version":3,"actor_id":"uuid","device_id":"uuid"}
```

`file_renamed`

```
id: 4
event: file_renamed
data: {"vault_uuid":"uuid","file_path":"notes/new-name.md","version":2,"actor_id":"uuid","device_id":"uuid","old_path":"notes/old-name.md"}
```

`ping` (every 30 seconds)

```
event: ping
data: {}
```

`reset` (no `id`), sent instead of the replay when `Last-Event-ID` is older than the retained
history. Discard the cursor, run a full resync (`GET /files/list`) and keep the stream open; live
events continue after it.

```
event: reset
data: {"reason":"cursor_expired"}
```

File events also carry `event_type` and `created_at` in `data`.

Ephemeral vault events (no `id`, not replayed):

| Event | Data |
|-------|------|
| `collab_active` / `collab_inactive` | `{"file_path"}` — first peer joined / last peer left a collab room |
| `member_joined` | `{"user_id","role","has_key"}` |
| `member_role_changed` | `{"user_id","role"}` |
| `member_removed` | `{"user_id"}` |
| `key_granted` | `{"user_id"}` |
| `member_key_changed` | `{"user_id"}` — the member's identity key changed; their vault key was dropped and must be granted again |
| `access_changed` | `{}` — groups, path access, roles or membership changed; refetch the overview and resync |

File and collab events are only delivered for paths the caller can view (renames match on either
path). Guests only receive member/key events about themselves. Replay is filtered the same way. On
`access_changed` the stream recomputes the caller's access without reconnecting.

**Errors**

| Status | Code | Condition |
|--------|------|-----------|
| 403 | `forbidden` | Vault access denied |
| 503 | `server_busy` | The user already has `limits.max_event_streams_per_user` streams open, or the instance reached `PITAYA_PROTECTION_MAX_SSE_TOTAL`; see `Retry-After` |
| 503 | `unavailable` | The server is draining |

A change of the caller's own role or removal closes the stream; reconnect to pick up the new
access. A write that cannot be flushed within 30 seconds closes the stream.

**Behavior**

- On connect, if `Last-Event-ID` is provided, server replays all missed events before streaming live events, or sends `reset` when the cursor has expired
- Ping every 30 seconds to keep connection alive through proxies
- In `cluster` mode, when an instance's PostgreSQL `LISTEN` connection reconnects it catches up on sync events it missed and rechecks every open stream's access
- Client should reconnect with exponential backoff (1s, 2s, 4s, 8s, cap 60s) using `Last-Event-ID`
- If SSE repeatedly fails, fall back to `GET /changes?since=<last_event_id>` every 30s

### GET /account/v1/events

One stream per device for what changes outside an open vault. Requires authentication and follows only
the caller's account. `features.account_events` announces it. A person can have
`limits.max_event_streams_per_user` of them open, counted apart from the vault streams.

Events carry no content: read the resource again when one arrives. They have no id and are not replayed,
so reload teams and invites after every connect. The same event can arrive twice.

| Event | Data | What to read again |
|-------|------|--------------------|
| `team_changed` | `{"team_id":"uuid"}` | That team: name, picture, members, roles, its vaults and who opens them. Owner and admins also get it when a pending invite changes |
| `teams_changed` | `{}` | The list of teams: the account created, joined or lost one |
| `invites_changed` | `{}` | `GET /teams/v1/invites` and `GET /vaults/v1/invites`. Sent only to an account that can list its invites by email |
| `reset` | `{"reason":"events_missed"}` | Teams and invites: the server may have missed events |
| `ping` | `{}` | Nothing. Every 30 seconds |

The first frame is `retry: 5000`. The stream closes when the device is revoked. `503` has the same
meaning as on the vault stream.

---

## Collab (Real-time Co-editing)

All collab routes are feature-gated by `collab` (`404 feature_disabled` when off).

### POST /sync/v1/vaults/{vaultID}/collab/tickets

Creates a short-lived, single-use ticket for the WebSocket collab endpoint, bound to user, vault
and path. Request a new ticket for every connection attempt.
Requires authentication and `view` access to `file_path`.

**URL Params**: `vaultID` (uuid)

**Request**

```json
{
  "file_path": "notes/diary.md"
}
```

**Response** `201`

```json
{
  "ticket": "string",
  "expires_at": "2026-06-18T12:00:00Z"
}
```

**Errors**

| Status | Condition |
|--------|-----------|
| 400 | Missing or invalid `file_path` or `vaultID` |
| 401 | Missing or invalid bearer token |
| 403 | Not a member of this vault, or no `view` access to the path |

### GET /sync/v1/vaults/{vaultID}/collab

WebSocket upgrade endpoint for real-time collaborative editing (Yjs CRDT). Authentication uses a ticket created by `POST /sync/v1/vaults/{vaultID}/collab/tickets`, valid for 60 seconds and consumed by the first connection that uses it.

Collab is always end-to-end encrypted. Every binary payload (`update`, `awareness`, `sync_step1`,
`sync_step2` and the `compact` state) is an envelope
`[0x01][nonce 12][AES-256-GCM ciphertext || tag 16]` with key `HKDF-SHA256(VEK, info "cortex/collab/v1")`
and AAD `utf8("cortex/collab/v1:" + vaultId)`. The server relays and stores envelopes as opaque bytes
and never reads them.

**URL Params**: `vaultID` (uuid)

**Query Params**

| Param | Required | Description |
|-------|----------|-------------|
| path | Yes | Vault-relative file path |
| ticket | Yes | Short-lived collab ticket bound to this path |
| frames | No | `binary` to use binary frames for Yjs payloads (see below) |

**Upgrade**: `101 Switching Protocols`

**Errors** (returned as HTTP before upgrade)

| Status | Condition |
|--------|-----------|
| 400 | Missing or invalid `path` or `vaultID` |
| 401 | Missing, invalid, expired or already used `ticket` |
| 403 | Not a member of this vault, or no `view` access to the path |
| 429 | `rate_limited`: the user already has `limits.max_collab_sockets_per_user` sockets open (`Retry-After: 5`) |
| 503 | Server is draining |

**Close codes** (WebSocket close frames after the upgrade)

| Code | Condition |
|------|-----------|
| `1001` | Server shutting down |
| `1008` | Room full (`PITAYA_COLLAB_MAX_PEERS_PER_ROOM`) |
| `1013` | Update buffer full, reconnect |
| `4402` | Unused; plan changes do not close the socket |
| `4403` | Access changed (role, rules or removal); reconnect to pick up the new access |
| `4408` | Client too slow to drain frames; reconnect and resync |
| `4429` | Client sent messages faster than `PITAYA_PROTECTION_COLLAB_MESSAGES_PER_SECOND` allows |

**Message Protocol**

Default: JSON text frames (binary payloads are base64 in `data`):

```json
{
  "type": "welcome | synced | sync_step1 | sync_step2 | update | awareness | compact | peer_joined | peer_left | ping | pong",
  "data": "<base64>",
  "up_to": 123,
  "v": 1,
  "client_id": "uuid",
  "from": { "client_id": "uuid", "user_id": "uuid", "display_name": "Ana", "avatar_url": "/avatars/v1/...", "can_write": true },
  "peer": { "...same shape as from" },
  "peers": [ { "...same shape as from" } ]
}
```

| Type | Direction | Description |
|------|-----------|-------------|
| `welcome` | server → client | First frame: protocol version `v` (currently `1`), own `client_id`, `from` (own identity), `peers` already in the room and `up_to` (highest persisted update id) |
| `synced` | server → client | Last frame of the initial backlog (`{"type":"synced"}`) |
| `sync_step1` | bidirectional | Yjs state vector request, relayed to peers (allowed for viewers) |
| `sync_step2` | server → client | Compacted document state sent on join. Clients must not send it: the server would persist and rebroadcast it like an `update` (dropped for viewers) |
| `update` | bidirectional | Incremental Yjs update; writers only (dropped for viewers). Also the answer to a peer's `sync_step1`, sent by one elected responder |
| `awareness` | bidirectional | Cursor/selection/presence payload, relayed to every peer |
| `compact` | client → server | Compacted Y.Doc state plus `up_to`; writers only; deletes persisted updates with id <= `up_to` (see compaction rules below) |
| `peer_joined` / `peer_left` | server → client | Presence changes (`peer` / `client_id`) |
| `ping` / `pong` | server ↔ client | Keepalive every 30s |

**Binary frames** (`?frames=binary`)

`sync_step1`, `sync_step2`, `update` and `awareness` travel as WebSocket binary messages with raw
envelope bytes instead of base64 JSON. Control messages (`welcome`, `synced`, `peer_joined`,
`peer_left`, `compact`, `ping`, `pong`) stay JSON text frames in both modes.

| Direction | Layout |
|-----------|--------|
| client → server | `[opcode u8][payload]` |
| server → client | `[opcode u8][client_id length u8][client_id][payload]` |

| Opcode | Type |
|--------|------|
| 1 | `sync_step1` |
| 2 | `sync_step2` |
| 3 | `update` |
| 4 | `awareness` |

`client_id` is the sender's id (empty for state the server sends on join); resolve the sender's
identity from `welcome.peers` / `peer_joined`. Unknown opcodes are ignored. A binary-mode client
may still send JSON text frames, and JSON and binary clients can share a room; the server encodes
each frame per recipient.

**Behavior**

- Every relayed frame carries `from`, stamped by the server from the authenticated session. Clients must use it instead of identity fields inside `data`.
- On join the server sends `welcome`, the compacted state (`sync_step2`), persisted updates, updates still buffered on that instance and finally `synced`. Clients reconcile with their local file only after `synced`.
- Only one elected client answers a peer's `sync_step1`, with an `update`; clients never send `sync_step2`.
- While a room is live, only one elected writer (the leader) uploads and downloads the file through file sync; the other peers adopt remote versions as their base without writing the file. See `docs/sync-client-guide.md`.
- Deleting a file deletes its collab document (compacted state and update log) in the same transaction; renaming moves it.
- Updates are buffered and flushed every `PITAYA_COLLAB_FLUSH_INTERVAL` (default 2s), when any peer leaves and during shutdown. Updates still buffered on the instance are read before the persisted document is loaded, so a joiner never misses an update that is being flushed.
- Each connection has an outgoing buffer of 1024 frames or `PITAYA_COLLAB_MAX_BUF_BYTES` of unread payload, whichever fills first; a client that falls behind it is closed with `4408`.
- Compaction rules: `up_to` is capped at the `up_to` the session received in its `welcome`, so a client can never delete updates it has not seen. A compaction whose `up_to` is not newer than the document's last compaction is ignored, so a slow client cannot overwrite a newer compacted state.
- Peers connected to different instances see each other; frames cross instances through PostgreSQL only when a room has remote peers.
- Tickets are HMAC-signed and work on any instance; each instance rejects a ticket it has already accepted.

---

### GET /sync/v1/vaults/{vaultID}/presence

Who is editing which file in the vault, across all instances.

**Response** `200`

```json
[
  { "file_path": "notes/a.md", "peers": [ { "client_id": "uuid", "user_id": "uuid", "display_name": "Ana", "avatar_url": "", "can_write": true } ] }
]
```

---

### GET /sync/v1/vaults/{vaultID}/collab/peers

REST endpoint to query current presence for a file. Requires authentication.

**URL Params**: `vaultID` (uuid)

**Query Params**

| Param | Required | Description |
|-------|----------|-------------|
| path | Yes | Vault-relative file path |

**Response** `200`

```json
{
  "vault_id": "uuid",
  "file_path": "string",
  "peer_count": 2,
  "peer_ids": ["uuid", "uuid"],
  "peers": [
    { "client_id": "uuid", "user_id": "uuid", "display_name": "Ana", "avatar_url": "/avatars/v1/...", "can_write": true }
  ]
}
```

**Errors**

| Status | Condition |
|--------|-----------|
| 400 | Missing or invalid `path` or `vaultID` |
| 401 | Unauthorized |
| 403 | Not a member of this vault, or no `view` access to the path |


---

## Account

All `/account/v1/me` routes require `Authorization` and `X-Device-ID`.

### GET /account/v1/me/

```json
{ "id": "uuid", "email": "ana@example.com", "display_name": "Ana", "locale": "pt-BR", "avatar_url": "/avatars/v1/<user>/<hash>.jpg", "email_verified": true, "has_public_key": true, "is_instance_admin": false, "created_at": "RFC3339" }
```

`is_instance_admin` is `true` for the first account on the server; instance admins can create vaults
when `PITAYA_VAULT_CREATION=admins` and set vault storage quotas.

### PATCH /account/v1/me/

`{ "display_name": "Ana", "locale": "pt-BR" }` (both optional; locale is `en` or `pt-BR`). Returns the account.

### PUT /account/v1/me/password

`{ "current_password": "...", "new_password": "...", "kdf_salt": "<base64>", "encrypted_private_key": "<base64>" }` → `204`. For `kdf_version: 1` accounts both passwords are auth keys and `kdf_salt` is required. Accounts that already store `encrypted_private_key` must also send the re-wrapped blob (the identity keypair is unchanged). Salt-only `kdf_version: 1` accounts send the new salt and omit `encrypted_private_key`. Legacy accounts must not send key fields. Revokes refresh tokens of every other device and emails a notice. `401 invalid_credentials` when the current password is wrong.

### POST /account/v1/me/email

`{ "password": "...", "new_email": "new@example.com" }`. `password` is the auth key for `kdf_version: 1` accounts.

- Email verification enabled: `202 {"status":"confirmation_sent"}`. Sends a confirmation link to the new address and a notice to the current one.
- Email verification disabled: `200 {"status":"changed"}`. The email changes immediately and is marked unverified.

`401 invalid_credentials` for a wrong password, `409 email_taken` if the address is in use.

### POST /account/v1/me/email/verification

Feature-gated by `email_verification`. Re-sends the verification email → `202 {"status":"verification_sent"}`. Accounts created with a code are already confirmed; this is for older ones.

### PUT /account/v1/me/avatar

Raw image body (JPEG, PNG, GIF or WebP, max `PITAYA_AVATAR_MAX_BYTES`). The image is center-cropped, resized and re-encoded as JPEG (metadata stripped). Returns the account with `avatar_url`. `400` for non-images, `413` when too large.

### DELETE /account/v1/me/avatar

→ `204`.

Avatar routes are feature-gated by `avatars`.

### GET /avatars/v1/{userID}/{file}

Public, content-addressed JPEG with `Cache-Control: public, max-age=31536000, immutable` and `ETag`.

### GET /account/v1/me/keys

```json
{ "kdf_version": 1, "kdf_salt": "<base64> | null", "public_key": "<base64> | null", "encrypted_private_key": "<base64> | null", "has_recovery": true }
```

### PUT /account/v1/me/keys

Sets up or replaces the account identity (also upgrades `kdf_version: 0` accounts). Rate limited.

```json
{
  "only_if_missing": false,
  "current_password": "current password (raw for kdf 0, auth key for kdf 1)",
  "password": "new auth key",
  "kdf_salt": "<base64 16 bytes>",
  "public_key": "<base64 32 bytes>",
  "encrypted_private_key": "<base64>",
  "recovery_wrapped_private_key": "<base64, optional>"
}
```

→ `200` with the `GET /account/v1/me/keys` shape. Sets the password hash from `password` and
`kdf_version: 1`. Sessions stay valid. When `public_key` differs from the stored one, the user's
vault keys are deleted and `member_key_changed` is emitted in every vault they belong to; the
recovery wrap is cleared unless a new one is sent. `401 invalid_credentials` for a wrong current
password, `400` for invalid key material.

`only_if_missing` (optional) creates the identity only for an account that has none, such as one
registered with `kdf_salt` only. When a `public_key` is already stored the answer is `409 keys_exist`
and nothing changes, so two devices that start at the same time cannot replace each other's identity.
On `409`, read `GET /account/v1/me/keys` again and open them with the password. A password that changed
on another device in the meantime gives `401 invalid_credentials`.

An account that stored its key with the older `PUT /account/v1/me/public-key` has a `public_key` and a
`null` `encrypted_private_key`. It also gets `409 keys_exist`: the private key exists only on the device
that made it. Ask the person to use that device. Only when it is lost, and after a warning, send the
request without `only_if_missing`. That replaces the identity and deletes the vault keys, which an owner
or admin then grants again.

### GET /account/v1/me/recovery

→ `200` `{ "public_key", "recovery_wrapped_private_key" }`, for a signed-in device that opens the private
key with the recovery key in place of the password. `404 not_found` when the account has none
(`has_recovery: false`). Counts toward the limit of the sign-in routes.

### PUT /account/v1/me/recovery

`{ "recovery_wrapped_private_key": "<base64>" }` → `200` keys shape. `409 keys_not_set_up` for
`kdf_version: 0` accounts.

### PUT /account/v1/me/public-key

`{ "public_key": "<base64 32-byte X25519 key>" }` → `204`. Allowed when the account has no public
key yet, including salt-only `kdf_version: 1` accounts. `409` when a `kdf_version: 1` account
already stores a different key (use `PUT /account/v1/me/keys`).

### GET /users/v1/{userID}/public-key

→ `{ "user_id": "uuid", "public_key": "<base64>" }`.

### GET /account/v1/overview

Everything a client needs after login in one call.

**Response** `200`

```json
{
  "account": { "...GET /account/v1/me/ shape" },
  "devices": [
    {
      "id": "uuid",
      "device_name": "string",
      "device_type": "string",
      "last_seen_at": "string",
      "created_at": "string",
      "revoked": false,
      "is_current": true,
      "vault_cursors": [ { "vault_id": "uuid", "last_event_id": 42, "synced_at": "RFC3339" } ]
    }
  ],
  "vaults": [ { "...vault object" } ],
  "invites": [ { "...invite object (pending invites for the caller)" } ],
  "subscription": { "...GET /subscription/v1/status shape, only when subscriptions are enabled" },
  "usage": { "...GET /subscription/v1/usage shape, only when subscriptions are enabled" }
}
```

`vault_cursors` come from `PUT /sync/v1/vaults/{vaultID}/cursor`.

### Email links (public)

Feature-gated: verify and confirm-change by `email_verification`, forgot and reset code by `password_reset`.
The other reset routes always exist, because `pitaya-sync reset-link <email>` makes a link without email.

| Route | Description |
|-------|-------------|
| `GET /account/v1/email/verify?token=` | HTML page with a confirm button |
| `POST /account/v1/email/verify` | Form (`token`) or JSON `{ "token" }`; JSON returns `200` / `404` |
| `GET /account/v1/email/confirm-change?token=` | HTML page with a confirm button |
| `POST /account/v1/email/confirm-change` | Form or JSON; `409` if the address was taken meanwhile |
| `POST /account/v1/password/forgot` | `{ "email" }` → always `202`. The email leads with an 8-character Crockford code such as `7F3K-9QXM`, valid for 15 minutes, and links to the page that chooses the new password, valid for an hour |
| `POST /account/v1/password/reset/code` | `{ "email", "code" }` → `{ "token", "expires_in": 900 }`. The token is a normal reset token. Any failure is `400 reset_code_invalid`. The code is single use, allows 5 attempts, and accepts lowercase, spaces, hyphens, `O` as `0`, and `I`/`L` as `1` |
| `GET /account/v1/password/reset?token=` | The account page, which reads the token from the address, removes it from there and asks for the new password and the recovery key. It answers the same for every token and never holds it in its HTML |
| `POST /account/v1/password/reset/prepare` | JSON `{ "token" }` → `{ "email", "has_identity", "public_key", "recovery_wrapped_private_key" }` (both keys nullable; `has_identity` without a recovery wrap means that the identity has to be replaced); does not consume the token; `404` for unknown or expired tokens |
| `POST /account/v1/password/reset` | JSON `{ "token", "password", "kdf_salt"?, "public_key"?, "encrypted_private_key"?, "recovery_wrapped_private_key"? }` (form posts are still accepted); revokes every session |

Reset with `kdf_salt` only keeps or makes the account `kdf_version: 1` when it has no identity yet.
Reset with `kdf_salt`, `public_key` and `encrypted_private_key` stores the identity. If the public
key differs from the stored one, the user's vault keys are deleted and `member_key_changed` is
emitted. A salt-only reset is `400` when the account already has identity keys. Without key fields
(old clients) the account returns to `kdf_version: 0`, its identity and recovery wrap are cleared,
its vault keys are deleted and `member_key_changed` is emitted.

Tokens are single use; GET never consumes them.

## Sharing

### Invite links

`POST /vaults/v1/{vaultID}/invites/` accepts an optional `encrypted_vault_key` and returns `invite_token` and `invite_url` once (replaying the same `id` issues a new token and re-sends the email). When mail is enabled the invitee receives an email with the same link.

| Route | Auth | Description |
|-------|------|-------------|
| `GET /invites/v1/{token}` | public | `{ vault_name, inviter_name, role, expires_at }`; `404`, `409` (used) or `410` (expired) |
| `GET /invite/{token}` | public | Landing page that opens `pitaya://invite/{token}?server={public URL}` keeping the URL fragment; shows vault, members, role and expiry, and help when the app does not open |
| `POST /invite/{token}/decline` | public | Form post from the landing page; deletes the invite and emails the inviter |
| `POST /vaults/v1/invites/accept` | yes | `{ "token" }` or `{ "invite_id" }`; returns the vault plus `encrypted_vault_key` when the invite carried one |

### Vault keys

| Route | Permission | Description |
|-------|------------|-------------|
| `GET /vaults/v1/{vaultID}/keys/me` | member | Own wrapped VEK on `e2e`; the raw vault key on `managed` |
| `PUT /vaults/v1/{vaultID}/keys/me` | member | `{ "encrypted_key" }` re-wrap own key. `400` on a managed vault |
| `GET /vaults/v1/{vaultID}/keys/pending` | admin | Members without a key who already have an identity to seal it to: `[{ user_id, role, public_key, display_name, email, avatar_url? }]`. A member without a `public_key` appears once they create it. `400` on a managed vault |
| `PUT /vaults/v1/{vaultID}/keys/{userID}` | admin | Grant a wrapped VEK to a member; emits `key_granted`. Insert-only: `409 key_exists` when the member already has a key, unless the caller outranks the member (never for the caller's own key). `400` on a managed vault |

On an `e2e` vault, `encrypted_key` is opaque to the server; clients seal the VEK to the member's
X25519 public key. Every member (guests included) receives the same vault key; path access is
enforced by the server, not by encryption.
