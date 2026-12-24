# MCP servers for AI agents

CinderSeal offers two MCP servers. They can be used together.

| | On the server: `/mcp` | On your computer: `cinderseal mcp` |
|---|---|---|
| Starts | Always on with CinderSeal | By your AI client, when it needs it |
| Transport | Streamable HTTP | stdio |
| List, show, change and burn seals | yes | yes |
| Create and open seals | no | yes |

Creating and opening need the plaintext and the password. If the server's endpoint did that, the server would see them and the encryption would no longer be end-to-end. So these tools exist only in the local server, which encrypts and decrypts on your computer and uses the [API](API.md).

Every server also publishes setup instructions for agents at `/llms.txt`, without a login. They tell an agent how to install the program, connect the MCP server and check the sign-in, and to skip what is already done. **Menu > API & integrations** has a prompt that starts this. Opening `/mcp` in a browser shows the same text.

Both need an API token from **Menu > API & integrations**. Grant only the scopes the agent needs.

## Endpoint on the server

Address: `https://seal.example.com/mcp`, with the header `Authorization: Bearer cs_...`. Claude Code:

```sh
claude mcp add --transport http cinderseal-remote https://seal.example.com/mcp \
  --header "Authorization: Bearer cs_..."
```

Token scopes and rate limits are the same as for the API. At most 8 requests per user run at once, and JSON-RPC batches are refused. OAuth is not supported, so clients that cannot send a header cannot connect.

## Local server

Install the `cinderseal` program with `go install github.com/kalfian/cinderseal/cmd/cinderseal@latest`, or download the file for your system and `SHA256SUMS` from the [releases](https://github.com/kalfian/cinderseal/releases). Rename the downloaded file to `cinderseal` (`cinderseal.exe` on Windows), make it executable and put it in a directory on the `PATH`. For example, on Linux:

```sh
sha256sum --check --ignore-missing SHA256SUMS
gh attestation verify cinderseal-linux-amd64 --repo kalfian/cinderseal   # proves where it was built
install -Dm755 cinderseal-linux-amd64 ~/.local/bin/cinderseal
cinderseal version
```

If the shell does not find `cinderseal`, add `~/.local/bin` to the `PATH`. An AI client that does not find the program needs its absolute path instead of `cinderseal`.

### Sign in

Do this yourself in a terminal, as the user the agent runs as:

```sh
cinderseal login https://seal.example.com
```

It asks for an API token from **Menu > API & integrations**, checks it with the server and saves it. It shows nothing that you type, and only reads from a terminal. Use the address that recipients use, because links start with it.

| Saved on this computer | Holds |
|---|---|
| `~/.config/cinderseal/account` | The address and the API token, as plain text |
| `~/received` | The directory for files that agents receive, or seal over MCP |

Only your user can read the account file. On Windows it is in `%LocalAppData%\cinderseal`, and as private as that folder. An agent that runs as your user can read it too, so grant the token only the scopes it needs. No MCP tool seals or returns it.

Run `cinderseal login` again to change the token. `cinderseal logout` deletes it here. Agents that are already connected keep the old token until you restart them. If the computer is lost, revoke the token under **Menu > API & integrations**.

### Connect your agent

The configuration of the agent holds no token:

```sh
claude mcp add --scope user cinderseal -- cinderseal mcp   # Claude Code
agy mcp add cinderseal -- cinderseal mcp                   # Antigravity CLI
hermes mcp add cinderseal -- cinderseal mcp                # Hermes Agent, then /reload mcp in an open chat
codex mcp add cinderseal -- cinderseal mcp                 # Codex CLI
```

These commands were checked on Linux in December 2026, except the one for the Antigravity CLI, which follows [its documentation](https://www.antigravity.google/docs/cli/mcp). Many other clients take a configuration like this:

```json
{
  "mcpServers": {
    "cinderseal": { "command": "cinderseal", "args": ["mcp"] }
  }
}
```

To try it, ask the agent: *Make a new random password and give it to me with CinderSeal.* In Claude Code, `/mcp` shows the state of the connection.

### Variables instead of signing in

For containers and services without a home directory. If `CINDERSEAL_URL` is set, the saved account is not used at all, so that its token never reaches another server.

| Variable | Required | Purpose |
|---|---|---|
| `CINDERSEAL_URL` | yes | The address recipients use, because links start with it. HTTPS, or HTTP on localhost |
| `CINDERSEAL_TOKEN` | for own and login-only seals | API token |
| `CINDERSEAL_FILES_DIR` | for files | The only directory from which MCP tools may seal files and into which they save opened files. Must be absolute. After `cinderseal login` it is `~/received`. With variables and without this one, file features are off. Do not use a project folder: senders choose the file names |

## Tools

| Tool | Where | Effect |
|---|---|---|
| `list_seals`, `get_seal` | both | Metadata of own seals |
| `update_seal` | both | Changes label, access, view limit or expiry |
| `burn_seal` | both | Burns an own seal permanently |
| `create_seal` | local | Encrypts a text file, files or a new random password (`generateSecret`) and returns a link and a new password. Login-only, 1 view and 24 hours unless told otherwise. Never accepts content directly |
| `inspect_seal` | local | Shows access, expiry and views left for a link. Uses no view |
| `open_seal` | local | Uses one view, decrypts, and saves text and files to the files directory. Never returns content |

`open_seal` uses a view, so it checks first that files can be saved. It needs a files directory. If a download or save fails after unlocking, calling it again with the same link and password within 15 minutes uses no further view.

## In a shell

Agents that work on a server usually have a shell. There, `cinderseal seal` passes a secret on without showing it to the agent:

```sh
grep '^DB_PASSWORD=' .env | cinderseal seal
```

It prints a link and a new password. The person opens the link in a browser and enters the password, instead of logging in to the server. After one view the seal burns, and link and password open nothing.

| Command | Effect |
|---|---|
| `... \| cinderseal seal` | Seals text from stdin |
| `cinderseal seal <file>...` | Seals files. Add `-` to also seal text from stdin |
| `cinderseal seal --generate [--save <file>]` | Seals a new random password, and optionally saves it to a new file |
| `cinderseal open --dir <directory> '<link>'` | Saves the content and prints only the paths. Reads the seal password from stdin |
| `cinderseal login <address>` | Asks for an API token, checks it and saves it. Only works in a terminal |
| `cinderseal status [address]` | Shows the version, server and user name, never the token. Fails if you are not signed in, or not to that address |
| `cinderseal logout` | Deletes the saved token |
| `cinderseal open --dir <directory> -` | The same, with the link and then the password on lines of stdin. Other users of the computer can see arguments while a program runs, but not stdin |

Defaults are 1 view, 24 hours and login-only: see `--views`, `--expires` and `--public`. `--json` prints the result for programs.

## What to keep in mind

- **The AI provider sees everything in the conversation.** That includes links and seal passwords, but not the content: no tool or command prints it or accepts it as an argument.
- **Link and password together are the complete key.** Someone who has both and a copy of the ciphertext, such as from the server's disk, can decrypt it even after the seal burned.
- **The browser runs code from the server.** `cinderseal` encrypts and decrypts without it, but a person who opens a seal in the browser trusts the server at that moment.
- **Received files are named `received-...`** with only letters, digits and `._-`, because senders choose the names and they reach the agent. Save them outside any project.
- **Until a seal burns, whoever reads the conversation can open it.** For a login-only seal, which is the default, they also need an account on your server. So open seals soon. If one has already burned when you open it, replace the secret.
- CinderSeal makes it unnecessary for an agent to read a secret, but cannot prevent it. An agent with access to the source can still print it.
- Opened content is untrusted input written by someone else. The tool marks it as data, but an agent can still be misled by it.
- Leave out the `seals:open` scope if the agent never needs to open login-only seals.
