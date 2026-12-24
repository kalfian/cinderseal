# HTTP API

The web app, the MCP server and other integrations all use this API. The status, seals and opening sections are the public API: before 1.0, breaking changes to them are listed in the release notes. Account and admin endpoints are internal.

Integrations must encrypt and decrypt on their own side as described in [CRYPTO.md](CRYPTO.md). There is deliberately no endpoint that accepts plaintext, a link key or a password.

JSON uses camelCase. Times are RFC 3339 UTC. Binary values in JSON are unpadded base64url. Sizes are bytes.

Errors: `{"error":{"code":"...","message":"English text"}}`. Extra members such as `field`, `attemptsRemaining` and `lockedUntil` are inside `error`. Clients translate by `code`. `429` responses include `Retry-After`.

Sessions use an HttpOnly, SameSite=Strict cookie. State-changing requests from other origins are rejected. All API responses are `Cache-Control: no-store`.

Common codes: `bad_request` 400, `validation` 422 (adds `field`), `unauthorized` 401, `password_change_required` 403, `forbidden` 403, `not_found` 404, `conflict` 409, `too_large` 413, `rate_limited` 429, `internal` 500.

## Status and account

| Method and path | Body | Result |
|---|---|---|
| GET `/api/status` | | `{baseUrl, setupRequired, registrationOpen, version, user: User or null, limits: {maxSealBytes, userQuotaBytes, maxFiles: 10, maxExpirySeconds: 2592000, defaultExpirySeconds: 86400, maxViews: 100}}` |
| POST `/api/setup` | `{token, username, password}` | 201 `{user}`, signs in. 409 `setup_done`, 403 `invalid_setup_token` |
| POST `/api/register` | `{username, password}` | 201 `{user}`, signs in. 403 `registration_closed`, 409 `username_taken` |
| POST `/api/login` | `{username, password}` | `{user}`. 401 `invalid_credentials` (also for disabled users), 403 `temporary_password_expired` |
| POST `/api/logout` | | 204 |
| POST `/api/account/password` | `{currentPassword, newPassword}` | `{user}`. Ends all other sessions. 422 when the new password equals the current one, 403 `wrong_password` |

`User = {id, username, role: "admin"|"user", mustChangePassword}`

Usernames match `^[a-z0-9][a-z0-9._-]{2,31}$` after lowercasing. Passwords are 8 to 256 characters. While `mustChangePassword` is true, only status, logout and the password change work; everything else returns `password_change_required`, including opening login-only seals. Public seals remain usable.

## API tokens

Integrations send `Authorization: Bearer <token>`. Tokens look like `cs_` followed by 43 base64url characters, act as the user who created them, and are shown once.

| Scope | Allows |
|---|---|
| `seals:read` | GET on `/api/seals` and `/api/seals/{id}` |
| `seals:write` | Create, change and burn own seals |
| `seals:open` | Open login-only seals. Public seals need no token |

`GET /api/status` accepts any valid token. Everything else (account, admin, token management) refuses tokens with 403 `token_not_allowed`. A missing scope returns 403 `insufficient_scope`. An invalid, expired or revoked token returns 401 `invalid_token` and never falls back to a cookie. While the user is disabled or must change their password, their tokens return `invalid_token`; they work again afterwards.

Any `Authorization` header is treated as an API token, so a reverse proxy that adds its own login must remove that header. For a token without `seals:open`, `info` on a login-only seal reports `loginRequired: true`, and `unlock` and `blob` return `insufficient_scope`.

These endpoints need a browser session:

| Method and path | Body | Result |
|---|---|---|
| GET `/api/tokens` | | `{tokens: ApiToken[]}`, newest first |
| POST `/api/tokens` | `{name, scopes, expiresInDays: 1..365 or null, currentPassword}` | 201 `{token: ApiToken, secret}`. 403 `wrong_password`, 409 `token_limit` above 20 |
| DELETE `/api/tokens/{id}` | | 204 |

`ApiToken = {id, name, scopes: string[], createdAt, expiresAt or null, lastUsedAt or null}`. Name is 1 to 60 characters, at least one scope is required, and `expiresInDays` must be present. `lastUsedAt` is accurate to about a minute.

A password change or reroll revokes all tokens of that user. A user can have the password checked 10 times in 15 minutes for changing it and creating tokens. Audit actions: `token_created`, `token_revoked` (target is the username, detail is the token name).

## Seals (signed in, own seals only)

`Seal = {id, label, access: "public"|"login", status: "active"|"burned", createdAt, expiresAt, sizeBytes, viewCount, maxViews: number or null, burnedAt or null, burnReason: "expired"|"views"|"owner"|"admin" or null}`

A seal whose views are used up is `burned` with reason `views` immediately, even while existing tickets can still download.

| Method and path | Body | Result |
|---|---|---|
| GET `/api/seals` | | `{seals: Seal[], usedBytes, quotaBytes}`, newest first |
| POST `/api/seals` | multipart, in order: `meta` (JSON), `blob` (binary) | 201 `{seal}`. 413 `too_large`, 409 `user_quota_exceeded` or `server_quota_exceeded` |
| GET `/api/seals/{id}` | | `{seal, events: SealEvent[]}` |
| PATCH `/api/seals/{id}` | any of `{label, access, maxViews, expiresAt}` | `{seal}`. 409 `seal_burned` |
| POST `/api/seals/{id}/burn` | | `{seal}`. Idempotent |

`meta = {cryptoVersion: 1, label, access, maxViews: 1..100 or null, expiresInSeconds: 300..2592000, salt, linkProofHash, openTokenHash}`. Label is at most 100 characters.

`maxViews` must be present in `meta`; null means no limit. A user can have at most 1000 active seals, otherwise 409 `seal_limit`. Records of burned seals are kept for 30 days, but only the newest 500 per user. A seal keeps its newest 200 events. At most 2 uploads per user and 32 overall run at once, otherwise 429. Transfers without progress for 30 seconds are cut off, uploads must then average at least 32 KB/s, and every transfer ends after 30 minutes. A 100 MB seal therefore needs about 0.5 Mbit/s.

`PATCH`: `maxViews` must be greater than `viewCount`, or null. A seal with a limit of 1 keeps it, so that its link and password never work again after that view. `expiresAt` must be in the future and at most 30 days after `createdAt`.

`SealEvent = {at, type: "created"|"opened"|"updated"|"locked"|"burned"|"admin_access_changed"|"admin_burned", detail: string}`. For access changes, `detail` is the new access mode.

## Opening a seal

Unknown, burned and expired seals, seals of a disabled user, and a wrong `linkProof`, all return the same 404 `seal_unavailable`.

| Method and path | Body | Result |
|---|---|---|
| POST `/api/open/{id}/info` | `{linkProof}` | `{access, loginRequired, cryptoVersion, salt, sizeBytes, expiresAt, viewsRemaining: number or null, lockedUntil or null}`. Uses no view |
| POST `/api/open/{id}/unlock` | `{linkProof, openToken, ticket}` | `{ticketExpiresAt}`. Uses one view |
| GET `/api/open/{id}/blob` | header `X-Seal-Ticket` | `application/octet-stream` ciphertext. Repeatable until the ticket expires |

`ticket` is 32 random bytes that the client chooses for each unlock and keeps. If the answer is lost, sending the same request again returns the same result without using another view, as long as the ticket is valid and even if the seal has burned because its views ran out.

`unlock` errors: 401 `login_required` (login-only without a usable session, checked before the password), 403 `wrong_password` with `attemptsRemaining`, 423 `seal_locked` with `lockedUntil`. The tenth wrong attempt locks the seal for 15 minutes and resets the counter; so does a correct one.

The tenth wrong attempt itself returns 403 with `attemptsRemaining: 0`; 423 starts with the next one. While the visitor's own password change is pending, login-only seals return `password_change_required` and `info` reports `loginRequired: true`. An invalid or expired ticket returns `seal_unavailable`. A malformed proof, token or ticket returns 422, and so does a ticket already used for another seal (field `ticket`, only after the correct password).

Tickets last 15 minutes but never beyond the expiry time. Burning by the owner, an admin or expiry removes data and tickets at once and cuts off running downloads. When views run out, data stays only until the last ticket expires. Login-only seals also need a session on `blob`.

## Admin

| Method and path | Body | Result |
|---|---|---|
| GET `/api/admin/users` | | `{users: AdminUser[]}` |
| POST `/api/admin/users` | `{username, role}` | 201 `{user: AdminUser, temporaryPassword}` |
| POST `/api/admin/users/{id}/reroll` | | `{user, temporaryPassword}`. Ends the user's sessions |
| PATCH `/api/admin/users/{id}` | `{role}` and/or `{disabled}` | `{user}` |
| DELETE `/api/admin/users/{id}` | | `{burnedSeals}` |
| GET `/api/admin/seals?status=&before=` | | `{seals: AdminSeal[], next: string or null, usedBytes, quotaBytes}`, newest first, 100 per page. `status` is `active` (default) or `burned`; pass `next` as `before` for the following page |
| PATCH `/api/admin/seals/{id}` | `{access}` | `{seal: AdminSeal}` |
| POST `/api/admin/seals/{id}/burn` | | `{seal: AdminSeal}` |
| GET, PATCH `/api/admin/settings` | any `Settings` field | `Settings` |
| GET `/api/admin/audit?before=` | | `{entries: [{id, at, actor, action, target, detail}], next: string or null}`, newest first, 100 per page, paged like seals. A bad `status` or `before` returns 422 |

`AdminUser = User + {disabled, createdAt, lastLoginAt or null, temporaryPasswordExpiresAt or null, activeSeals, usedBytes}`

`AdminSeal = Seal without label, plus {owner: username}`

`Settings = {registrationOpen, maxSealBytes: 1 MiB..100 MiB, userQuotaBytes, serverQuotaBytes}`. Defaults: false, 20 MiB, 500 MiB, 10 GiB.

The last enabled admin cannot be disabled, demoted or deleted: 409 `last_admin`. Admins cannot disable or delete themselves: 409 `cannot_modify_self`. Temporary passwords are shown once and expire after 72 hours. Lower limits do not affect existing seals. `last_admin` is checked before `cannot_modify_self`; demoting yourself works while another enabled admin exists. Quotas accept 1 MiB to 1 PiB. Deleting a user removes their seals and records; `burnedSeals` counts those that were still active.

Audit actions: `setup_completed`, `user_registered`, `user_created`, `password_rerolled`, `role_changed`, `user_disabled`, `user_enabled`, `user_deleted`, `settings_changed`, `backup_restored`, `seal_access_changed`, `seal_burned`. Command-line actions have the actor `(cli)`. For seals, `target` is the seal ID and `detail` names the owner.

## Rate limits

Limits apply per client address (per /64 for IPv6) unless noted. Exceeding one returns 429 with `Retry-After`.

| What | Limit |
|---|---|
| Failed logins | 10 per address and username, 50 per address, 500 per IPv6 /48, in 15 minutes |
| Setup attempts | 10 in 15 minutes |
| Checks of the current password, for a new password or token | 10 per session in 15 minutes |
| Registrations | 10 per hour |
| Requests to open seals | 900 in 15 minutes |
| Unknown seals or wrong link proofs; invalid API tokens | 60 each in 15 minutes. Valid requests still pass |
| New seals | 300 per user per hour |
| Uploads that did not finish | 10 per user in 15 minutes |
| Changes to seals | 300 per user per hour. Burning has a separate limit of the same size. Requests that change nothing are free |
| Running transfers | 4 uploads and 32 downloads per address |
| New API tokens | 30 per user per hour |
| Successful logins | 30 per address and username in 15 minutes. A user keeps the newest 20 sessions |
