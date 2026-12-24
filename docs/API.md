# HTTP API

Internal API for the bundled web app; it may change between releases. JSON uses camelCase. Times are RFC 3339 UTC. Binary values in JSON are unpadded base64url. Sizes are bytes.

Errors: `{"error":{"code":"...","message":"English text"}}`. Clients translate by `code`. `429` responses include `Retry-After`.

Sessions use an HttpOnly, SameSite=Strict cookie. State-changing requests from other origins are rejected. All API responses are `Cache-Control: no-store`.

Common codes: `bad_request` 400, `validation` 422 (adds `field`), `unauthorized` 401, `password_change_required` 403, `forbidden` 403, `not_found` 404, `conflict` 409, `too_large` 413, `rate_limited` 429, `internal` 500.

## Status and account

| Method and path | Body | Result |
|---|---|---|
| GET `/api/status` | | `{setupRequired, registrationOpen, version, user: User or null, limits: {maxSealBytes, userQuotaBytes, maxFiles: 10, maxExpirySeconds: 2592000, defaultExpirySeconds: 86400, maxViews: 100}}` |
| POST `/api/setup` | `{token, username, password}` | 201 `{user}`, signs in. 409 `setup_done`, 403 `invalid_setup_token` |
| POST `/api/register` | `{username, password}` | 201 `{user}`, signs in. 403 `registration_closed`, 409 `username_taken` |
| POST `/api/login` | `{username, password}` | `{user}`. 401 `invalid_credentials` (also for disabled users), 403 `temporary_password_expired` |
| POST `/api/logout` | | 204 |
| POST `/api/account/password` | `{currentPassword, newPassword}` | `{user}`. Ends all other sessions. 422 when the new password equals the current one, 403 `wrong_password` |

`User = {id, username, role: "admin"|"user", mustChangePassword}`

Usernames match `^[a-z0-9][a-z0-9._-]{2,31}$` after lowercasing. Passwords are 8 to 256 characters. While `mustChangePassword` is true, only status, logout and the password change work; everything else returns `password_change_required`, including opening login-only seals. Public seals remain usable.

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

`PATCH`: `maxViews` must be greater than `viewCount`, or null. `expiresAt` must be in the future and at most 30 days after `createdAt`.

`SealEvent = {at, type: "created"|"opened"|"updated"|"locked"|"burned"|"admin_access_changed"|"admin_burned", detail: string}`. For access changes, `detail` is the new access mode.

## Opening a seal

Unknown, burned and expired seals, and a wrong `linkProof`, all return the same 404 `seal_unavailable`.

| Method and path | Body | Result |
|---|---|---|
| POST `/api/open/{id}/info` | `{linkProof}` | `{access, loginRequired, cryptoVersion, salt, sizeBytes, expiresAt, viewsRemaining: number or null, lockedUntil or null}`. Uses no view |
| POST `/api/open/{id}/unlock` | `{linkProof, openToken}` | `{ticket, ticketExpiresAt}`. Uses one view |
| GET `/api/open/{id}/blob` | header `X-Seal-Ticket` | `application/octet-stream` ciphertext. Repeatable until the ticket expires |

`unlock` errors: 401 `login_required` (login-only without a usable session, checked before the password), 403 `wrong_password` with `attemptsRemaining`, 423 `seal_locked` with `lockedUntil`. The tenth wrong attempt locks the seal for 15 minutes and resets the counter; so does a correct one.

Tickets last 15 minutes but never beyond the expiry time. Burning by the owner, an admin or expiry removes data and tickets at once. When views run out, data stays only until the last ticket expires. Login-only seals also need a session on `blob`.

## Admin

| Method and path | Body | Result |
|---|---|---|
| GET `/api/admin/users` | | `{users: AdminUser[]}` |
| POST `/api/admin/users` | `{username, role}` | 201 `{user: AdminUser, temporaryPassword}` |
| POST `/api/admin/users/{id}/reroll` | | `{user, temporaryPassword}`. Ends the user's sessions |
| PATCH `/api/admin/users/{id}` | `{role}` and/or `{disabled}` | `{user}` |
| DELETE `/api/admin/users/{id}` | | `{burnedSeals}` |
| GET `/api/admin/seals` | | `{seals: AdminSeal[], usedBytes, quotaBytes}` |
| PATCH `/api/admin/seals/{id}` | `{access}` | `{seal: AdminSeal}` |
| POST `/api/admin/seals/{id}/burn` | | `{seal: AdminSeal}` |
| GET, PATCH `/api/admin/settings` | any `Settings` field | `Settings` |
| GET `/api/admin/audit` | | `{entries: [{id, at, actor, action, target, detail}]}`, newest 200 |

`AdminUser = User + {disabled, createdAt, lastLoginAt or null, temporaryPasswordExpiresAt or null, activeSeals, usedBytes}`

`AdminSeal = Seal without label, plus {owner: username}`

`Settings = {registrationOpen, maxSealBytes: 1 MiB..100 MiB, userQuotaBytes, serverQuotaBytes}`. Defaults: false, 20 MiB, 500 MiB, 10 GiB.

The last enabled admin cannot be disabled, demoted or deleted: 409 `last_admin`. Admins cannot disable or delete themselves: 409 `cannot_modify_self`. Temporary passwords are shown once and expire after 72 hours. Lower limits do not affect existing seals. `last_admin` is checked before `cannot_modify_self`; demoting yourself works while another enabled admin exists. Quotas accept 1 MiB to 1 PiB. Deleting a user removes their seals and records; `burnedSeals` counts those that were still active.

Audit actions: `setup_completed`, `user_registered`, `user_created`, `password_rerolled`, `role_changed`, `user_disabled`, `user_enabled`, `user_deleted`, `settings_changed`, `backup_restored`, `seal_access_changed`, `seal_burned`. Command-line actions have the actor `(cli)`. For seals, `target` is the seal ID and `detail` names the owner.
