# MCP servers for AI agents

CinderSeal offers two MCP servers. They can be used together.

| | On the server: `/mcp` | On your computer: `cinderseal mcp` |
|---|---|---|
| Starts | Always on with CinderSeal | By your AI client, when it needs it |
| Transport | Streamable HTTP | stdio |
| List, show, change and burn seals | yes | yes |
| Create and open seals | no | yes |

Creating and opening need the plaintext and the password. If the server's endpoint did that, the server would see them and the encryption would no longer be end-to-end. So these tools exist only in the local server, which encrypts and decrypts on your computer and uses the [API](API.md).

Every server also publishes setup instructions for agents at `/llms.txt`, without a login. Give an agent that address, such as `https://seal.example.com/llms.txt`, and it can read what to do and what it needs. Opening `/mcp` in a browser shows the same text.

Both need an API token from **Menu > API & integrations**. Grant only the scopes the agent needs.

## Endpoint on the server

Address: `https://seal.example.com/mcp`, with the header `Authorization: Bearer cs_...`. Claude Code:

```sh
claude mcp add --transport http cinderseal https://seal.example.com/mcp \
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

### Connect your agent

Do this yourself in a terminal, as the user the agent runs as. The second line asks for the API token without showing it, so it reaches neither the chat nor the shell history. Then run the command for your agent in the same terminal:

```sh
mkdir -p ~/received
printf 'API token: '; read -rs CINDERSEAL_TOKEN; echo
```

Claude Code:

```sh
claude mcp add --scope user cinderseal-local \
  -e CINDERSEAL_URL=https://seal.example.com \
  -e CINDERSEAL_TOKEN="$CINDERSEAL_TOKEN" \
  -e CINDERSEAL_FILES_DIR="$HOME/received" \
  -- cinderseal mcp
```

Antigravity CLI (`agy`):

```sh
agy mcp add \
  -e CINDERSEAL_URL=https://seal.example.com \
  -e CINDERSEAL_TOKEN="$CINDERSEAL_TOKEN" \
  -e CINDERSEAL_FILES_DIR="$HOME/received" \
  cinderseal-local -- cinderseal mcp
```

Hermes Agent (then `/reload mcp` in an open chat):

```sh
hermes mcp add cinderseal-local \
  --env CINDERSEAL_URL=https://seal.example.com \
  CINDERSEAL_TOKEN="$CINDERSEAL_TOKEN" \
  CINDERSEAL_FILES_DIR="$HOME/received" \
  -- cinderseal mcp
```

Codex CLI:

```sh
codex mcp add cinderseal-local \
  --env CINDERSEAL_URL=https://seal.example.com \
  --env CINDERSEAL_TOKEN="$CINDERSEAL_TOKEN" \
  --env CINDERSEAL_FILES_DIR="$HOME/received" \
  -- cinderseal mcp
```

The commands for Claude Code, Hermes Agent and Codex CLI were tested on Linux in December 2026. The one for the Antigravity CLI follows [its documentation](https://www.antigravity.google/docs/cli/mcp).

OpenCode 2 reads `opencode.jsonc`. It takes the token from the environment in which it starts:

```json
{
  "mcp": {
    "servers": {
      "cinderseal-local": {
        "type": "local",
        "command": ["cinderseal", "mcp"],
        "environment": {
          "CINDERSEAL_URL": "https://seal.example.com",
          "CINDERSEAL_TOKEN": "{env:CINDERSEAL_TOKEN}"
        }
      }
    }
  }
}
```

Many other clients take a configuration like this:

```json
{
  "mcpServers": {
    "cinderseal-local": {
      "command": "cinderseal",
      "args": ["mcp"],
      "env": {
        "CINDERSEAL_URL": "https://seal.example.com",
        "CINDERSEAL_TOKEN": "cs_..."
      }
    }
  }
}
```

Except for OpenCode as shown, the agent keeps the token as plain text in its own configuration file. Grant only the scopes it needs, never share that file, and revoke the token under **Menu > API & integrations** if the computer is lost.

To try it, ask the agent: *Make a new random password and give it to me with CinderSeal.* In Claude Code, `/mcp` shows the state of the connection.

| Variable | Required | Purpose |
|---|---|---|
| `CINDERSEAL_URL` | yes | The address recipients use, because links start with it. HTTPS, or HTTP on localhost |
| `CINDERSEAL_TOKEN` | for own and login-only seals | API token |
| `CINDERSEAL_PASSWORD_FILE` | no | Another place for the file with your [personal password](#personal-password). Must be absolute |
| `CINDERSEAL_FILES_DIR` | for files | The only directory from which files may be sealed and into which opened files are saved. Must be absolute. Without it, file features are off. Do not use a project folder: senders choose the file names |

## Tools

| Tool | Where | Effect |
|---|---|---|
| `list_seals`, `get_seal` | both | Metadata of own seals |
| `update_seal` | both | Changes label, access, view limit or expiry |
| `burn_seal` | both | Burns an own seal permanently |
| `create_seal` | local | Encrypts a text file, files or a new random password (`generateSecret`) and returns a link, and a password unless a personal one is set up. Login-only, 1 view and 24 hours unless told otherwise. Never accepts content directly |
| `inspect_seal` | local | Shows access, expiry and views left for a link. Uses no view |
| `open_seal` | local | Uses one view, decrypts, and saves text and files to the files directory. Never returns content |

`open_seal` uses a view, so it checks first that files can be saved. It needs a files directory. If a download or save fails after unlocking, calling it again with the same link and password within 15 minutes uses no further view.

## Personal password

Opening a seal needs its link and a password. If the agent passed on both, the conversation would hold everything it takes to open the seal. So choose a password once that only you know, on the computer where the agent works. Run this yourself in a terminal:

```sh
cinderseal password
```

It asks for 14 to 256 characters without showing them, and saves them in `~/.config/cinderseal/password` (`%LocalAppData%\cinderseal\password` on Windows), which only your user can read. From then on, all seals that your user makes there with `cinderseal` get this password, and the agent shows only the link. An agent that runs as another user, or in a container, needs its own. You type the password when you open one.

- Do not use the password of an account. One password protects all these seals, so make it long, such as several random words.
- If the file exists but cannot be used, for example because other users can read it, nothing is sealed. A generated password never takes its place silently.
- On Windows, CinderSeal cannot check who can read the file. It is as private as its folder.
- `CINDERSEAL_FILES_DIR` must not contain the file or its folder. No MCP tool seals it.
- For someone else, use `--random-password`, or `randomPassword` over MCP. The seal then gets its own password, which is printed.
- It also works in the other direction: seal a secret in the browser with your personal password, and give the agent only the link. It opens it with `--personal-password`, or over MCP without a password. The agent can do that without seeing the password.
- The agent runs as your user, so it can read the file if it tries. But an agent there can also reach the secrets themselves.
- To change the password, delete the file and run the command again. Existing seals keep the old one.

Without a personal password, each seal gets a generated one, which appears next to the link. Whoever reads the conversation can then open the seal until it burns.

## In a shell

Agents that work on a server usually have a shell. There, `cinderseal seal` passes a secret on without showing it to the agent:

```sh
export CINDERSEAL_URL=https://seal.example.com CINDERSEAL_TOKEN=cs_...
grep '^DB_PASSWORD=' .env | cinderseal seal
```

It prints a link. The person opens it in a browser and types their [personal password](#personal-password), instead of logging in to the server. After one view the seal burns and the link no longer opens it.

| Command | Effect |
|---|---|
| `... \| cinderseal seal` | Seals text from stdin |
| `cinderseal seal <file>...` | Seals files. Add `-` to also seal text from stdin |
| `cinderseal seal --generate [--save <file>]` | Seals a new random password, and optionally saves it to a new file |
| `cinderseal open --dir <directory> '<link>'` | Saves the content and prints only the paths. Reads the seal password from stdin |
| `cinderseal open --personal-password ...` | The same with your personal password |
| `cinderseal password [file]` | Asks for a new personal password and saves it. Only works in a terminal |
| `cinderseal open --dir <directory> -` | The same, with the link and then the password on lines of stdin. Other users of the computer can see arguments while a program runs, but not stdin |

Defaults are 1 view, 24 hours and login-only: see `--views`, `--expires`, `--public` and `--random-password`. `--json` prints the result for programs.

## What to keep in mind

- **The AI provider sees everything in the conversation.** That includes links and generated seal passwords, but not your personal password or the content: no tool or command prints them or accepts them as an argument.
- **Link and password together are the complete key.** Someone who has both and a copy of the ciphertext, such as from the server's disk, can decrypt it even after the seal burned. With a personal password, the conversation holds only the link.
- **The browser runs code from the server.** `cinderseal` encrypts and decrypts without it, but a person who opens a seal in the browser trusts the server at that moment.
- **Received files are named `received-...`** with only letters, digits and `._-`, because senders choose the names and they reach the agent. Save them outside any project.
- **Without a personal password, whoever reads the conversation can open a seal until it burns.** A seal for one view shows this: if it has already burned when the recipient opens it, replace the secret. Login-only seals also need an account.
- CinderSeal makes it unnecessary for an agent to read a secret, but cannot prevent it. An agent with access to the source can still print it.
- Opened content is untrusted input written by someone else. The tool marks it as data, but an agent can still be misled by it.
- Leave out the `seals:open` scope if the agent never needs to open login-only seals.
