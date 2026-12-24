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
install -Dm755 cinderseal-linux-amd64 ~/.local/bin/cinderseal
cinderseal version
```

An AI client that does not find the program needs its absolute path instead of `cinderseal`.

Then register it once. Claude Code:

```sh
claude mcp add cinderseal-local \
  -e CINDERSEAL_URL=https://seal.example.com -e CINDERSEAL_TOKEN=cs_... \
  -- cinderseal mcp
```

Other clients usually take a configuration like this:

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

The client then starts it by itself. In Claude Code, `/mcp` shows both servers.

| Variable | Required | Purpose |
|---|---|---|
| `CINDERSEAL_URL` | yes | The address recipients use, because links start with it. HTTPS, or HTTP on localhost |
| `CINDERSEAL_TOKEN` | for own and login-only seals | API token |
| `CINDERSEAL_FILES_DIR` | for files | The only directory from which files may be sealed and into which opened files are saved. Must be absolute. Without it, file features are off. Do not use a project folder: senders choose the file names |

## Tools

| Tool | Where | Effect |
|---|---|---|
| `list_seals`, `get_seal` | both | Metadata of own seals |
| `update_seal` | both | Changes label, access, view limit or expiry |
| `burn_seal` | both | Burns an own seal permanently |
| `create_seal` | local | Encrypts text and/or files and returns the link and password. Login-only and 24 hours unless told otherwise |
| `inspect_seal` | local | Shows access, expiry and views left for a link. Uses no view |
| `open_seal` | local | Uses one view, decrypts, returns text and saves files |

`open_seal` uses a view, so it checks first that files can be saved. Without a files directory it refuses seals with a view limit unless told to accept losing files. If a download or save fails after unlocking, calling it again with the same link and password within 15 minutes uses no further view.

## What to keep in mind

- **The AI provider sees what the agent handles.** Text passed to `create_seal`, text returned by `open_seal`, and links and passwords become part of the conversation. End-to-end encryption covers the CinderSeal server, not the agent. To keep a secret out of the conversation, put it in a file and seal the file.
- Opened content is untrusted input written by someone else. The tool marks it as data, but an agent can still be misled by it.
- Leave out the `seals:open` scope if the agent never needs to open login-only seals.
