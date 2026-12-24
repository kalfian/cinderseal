# Architecture

One Go binary serves the API and the embedded React app. SQLite holds metadata; ciphertext blobs are files on disk.

```
cmd/cinderseal     entry point and CLI
internal/config    environment configuration
internal/store     SQLite schema, migrations, queries
internal/blob      ciphertext files
internal/app       business rules: accounts, seals, settings, cleanup
internal/httpapi   routes, sessions, rate limits, security headers
internal/webui     embedded web build
client             Go client: encryption (docs/CRYPTO.md) and API calls
internal/mcpserver MCP tools on top of client; also serves /mcp, without the tools that handle secrets
web/               React app (Vite); src/lib/crypto implements docs/CRYPTO.md
```

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `CINDERSEAL_ADDR` | `127.0.0.1:8080`, in the image `:8080` | Listen address |
| `CINDERSEAL_DATA_DIR` | `./data` | Database and blobs |
| `CINDERSEAL_BASE_URL` | `http://localhost:8080` | Public URL. Must be HTTPS unless the host is localhost |
| `CINDERSEAL_TRUSTED_PROXIES` | empty | Comma-separated CIDRs whose `X-Forwarded-For` is trusted. Required with an HTTPS base URL, because otherwise all visitors share one rate limit and anyone can lock the others out. `none` accepts that. The proxy must set or append the header itself |

## Commands

- `cinderseal serve` (default)
- `cinderseal admin reroll <username>`: print a new temporary password
- `cinderseal backup <file>`: accounts and settings only, mode 0600, refuses to overwrite. `-` writes to stdout
- `cinderseal restore <file>`: only into an instance without users
- `cinderseal seal`, `cinderseal open`, `cinderseal mcp`: clients for terminals and agents, see [MCP.md](MCP.md)
- `cinderseal healthcheck`, `cinderseal version`

## Rules

- While no user exists, `serve` prints a one-time setup token to the log.
- Views are counted in one database transaction, so parallel requests cannot exceed the limit.
- A cleanup job runs at startup and every minute: it burns expired seals, removes drained and orphaned blobs, and deletes burned-seal records after 30 days and audit entries after 90 days.
- Burning clears the salt and token hashes and deletes the blob. SQLite runs with `secure_delete`.
- Passwords are hashed with Argon2id. Session, ticket and setup tokens are 256-bit random; the database stores only their hashes.
- No telemetry and no outbound requests.
