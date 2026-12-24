# Threat model

CinderSeal has not had an independent security audit.

## Protected against

| Situation | Protection |
|---|---|
| Stolen database, disk or backup | Contents and file names are ciphertext. Decryption needs the link key and the password |
| Leaked link | The password is still required. The server locks a seal for 15 minutes after 10 wrong attempts |
| Leaked password | Useless without the link |
| Link-preview bots | Viewing the page does not use up a view. The fragment is not sent in requests |
| Curious administrator using the admin panel | The panel shows metadata only. No contents, file names or labels. An administrator can still reset a user's password, sign in as that user and read labels; the user would notice the changed password |
| Guessing seal IDs | IDs are 128-bit random. Unknown, burned and unproven seals give the same response |

## Not protected against

- **A server that is actively malicious.** It delivers the JavaScript, so whoever controls it can replace the code and steal keys and passwords from later visits. It can also ignore burn rules.
- **Someone with both link and password.** Send them through different channels.
- **Recipients.** They can copy, screenshot or save what they open.
- **AI agents using the MCP server.** Their provider sees links, seal passwords and any text the agent puts into or reads from the conversation. The tools avoid content there by default, but cannot stop an agent that reads a secret at its source. See [MCP.md](MCP.md).
- **Compromised devices or browser extensions** on either side.
- **Copies outside CinderSeal.** Disk or VM snapshots can keep ciphertext of burned seals. SSDs may keep deleted blocks.

- **A leaked link combined with a stolen database or a malicious server.** Password guessing then happens offline, slowed only by Argon2id, and the 10-attempt lock does not apply. Generated passwords (about 118 bits) resist this; short manual ones may not.
- **Changed policy on a malicious server.** Expiry, view limits and access mode are enforced by the server, not by cryptography.

- **Browser history.** The full link, with its key, stays in the recipient's history and any history sync. The password does not.
- **Nuisance locking.** Someone with only the link of a seal can keep it locked by entering wrong passwords.

## What the server knows

Creator, label (not encrypted), access mode, creation and expiry time, approximate total size, view count and burn reason. Reverse proxies may log IP addresses and seal IDs.
CinderSeal does not store recipient IP addresses in its database. It uses them in memory for rate limiting.
