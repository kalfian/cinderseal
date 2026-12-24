# MCP server

`cinderseal mcp` lets AI agents create, manage and open seals. It runs on the agent's computer over stdio, encrypts and decrypts there, and talks to your CinderSeal server through the [API](API.md). A remote MCP endpoint on the server would have to see the plaintext, so there is none.

## Configuration

| Variable | Required | Purpose |
|---|---|---|
| `CINDERSEAL_URL` | yes | The address recipients use, because links start with it. HTTPS, or HTTP on localhost |
| `CINDERSEAL_TOKEN` | for own and login-only seals | API token. Grant only the scopes you need |
| `CINDERSEAL_FILES_DIR` | for files | The only directory from which files may be sealed and into which opened files are saved. Must be absolute. Without it, file features are off. Do not use a project folder: senders choose the file names |

```json
{
  "mcpServers": {
    "cinderseal": {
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

## Tools

| Tool | Effect |
|---|---|
| `create_seal` | Encrypts text and/or files and returns the link and password. Login-only and 24 hours unless told otherwise |
| `list_seals`, `get_seal` | Metadata of own seals |
| `update_seal` | Changes label, access, view limit or expiry |
| `burn_seal` | Burns an own seal permanently |
| `inspect_seal` | Shows access, expiry and views left for a link. Uses no view |
| `open_seal` | Uses one view, decrypts, returns text and saves files |

`open_seal` uses a view, so it checks first that files can be saved. Without a files directory it refuses seals with a view limit unless told to accept losing files. If a download or save fails after unlocking, calling it again with the same link and password within 15 minutes uses no further view.

## What to keep in mind

- **The AI provider sees what the agent handles.** Text passed to `create_seal`, text returned by `open_seal`, and generated links and passwords become part of the conversation. End-to-end encryption covers the CinderSeal server, not the agent. To keep a secret out of the conversation, put it in a file and seal the file.
- Opened content is untrusted input written by someone else. The tool marks it as data, but an agent can still be misled by it.
- Leave out the `seals:open` scope if the agent never needs to open login-only seals.
