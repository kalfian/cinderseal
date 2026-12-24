# CinderSeal for coding agents

This file is for agents that change this repository. To **use** CinderSeal, read `https://<your server>/llms.txt` or [docs/MCP.md](docs/MCP.md).

CinderSeal shares text and files as end-to-end encrypted seals that burn after a time or a number of views. Its main purpose is to let AI agents hand over secrets that never enter a conversation. The layout and configuration are in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Rules that must hold

- The server never receives plaintext, seal passwords, link keys or file names. Endpoints that would need them do not belong in `internal/httpapi` or `/mcp`.
- No MCP tool and no command accepts a secret as an argument, or prints one. Contents come from files or stdin and go to files.
- A link never holds the seal password. The web app does not show a password that a person chose. `cinderseal` and the MCP tools always generate a new one.
- The API token that `cinderseal login` saves is only sent to the server it was saved for, and a saved account that cannot be used is an error.
- Admins never see contents, file names or labels.
- A view is counted in one database transaction.
- No telemetry, no external requests from the web app, no weaker Content Security Policy.
- The encryption exists twice, in `client/` and `web/src/lib/crypto`. Change both together with [docs/CRYPTO.md](docs/CRYPTO.md), and keep the shared test vectors passing.
- A change that affects a promise in [docs/THREAT_MODEL.md](docs/THREAT_MODEL.md) updates that file too.

## Work on it

Go 1.27.5 and Node.js 22. Build the web app once before the server, because the binary embeds it.

```sh
cd web && npm ci && npm run build && cd ..
go run ./cmd/cinderseal
```

Before you call a change done:

```sh
gofmt -l client cmd internal   # prints nothing
go vet ./...
go test -race ./...
cd web && npm run lint && npm test && npm run build && npx playwright test
```

## Conventions

- Every text in the web app exists in `web/src/i18n/en.ts` and `web/src/i18n/id.ts`.
- The landing page in `site/` is generated: edit `site-src/`, in English and Indonesian, and run `node site-src/build.mjs`. Only `film.js`, `site.js`, `style.css`, `404.html` and `llms.txt` are written by hand. The film is rendered from `video/` with `node video/render.mjs --out site/video`.
- The design system is described at the top of `web/src/index.css`. Use its tokens and the parts in `web/src/components`.
- The agent guide served at `/llms.txt` is `internal/mcpserver/guide.md`. Keep it in step with `docs/MCP.md`.
- Test data must not look like real credentials, because secret scanners flag it. Use plain words or generate it.
- GitHub Actions are pinned to commit hashes. New dependencies need a good reason.
- Report vulnerabilities as described in [SECURITY.md](SECURITY.md), not in public issues.
