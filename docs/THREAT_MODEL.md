# Threat model

CinderSeal has not had an independent security audit.

## Protected against

| Situation | Protection |
|---|---|
| Stolen database, disk or backup | Contents and file names are ciphertext. Decryption needs the link key and the password |
| Leaked link without the password | The password is still required. The server locks a seal for 15 minutes after 10 wrong attempts |
| Leaked password | Useless without the link |
| Conversation with an AI agent that holds only links | With a [personal password](MCP.md#personal-password), the provider and later readers lack the password |
| Link-preview bots | Viewing the page does not use up a view. The fragment is not sent in requests |
| Curious administrator using the admin panel | The panel shows metadata only. No contents, file names or labels. An administrator can still reset a user's password, sign in as that user and read labels; the user would notice the changed password |
| Guessing seal IDs | IDs are 128-bit random. Unknown, burned and unproven seals give the same response |

## Not protected against

- **A server that is actively malicious.** It delivers the JavaScript, so whoever controls it can replace the code and steal keys and passwords from later visits. It can also ignore burn rules.
- **Someone with both link and password.** Until the seal burns, they can open it, unless it is login-only and they have no account. With a copy of the ciphertext, from the disk, a snapshot or a malicious server, they can decrypt it even later. Send link and password through different channels. An AI agent without a personal password puts both into the conversation.
- **Someone who learns a personal password.** It opens every seal that was made with it, if they also have the link. The file is readable by the user the agent runs as, including the agent. The agent can also open such seals from their link without reading the file.
- **Someone who reads the saved API token.** `cinderseal login` keeps it as plain text in a file that only the user can read, which includes the agent. With it they can list, change, burn and make seals, as far as its scopes allow. They cannot decrypt a seal without its link and password. The token is only sent to the server it was saved for.
- **Recipients.** They can copy, screenshot or save what they open.
- **AI agents using the MCP server.** Their provider sees links and generated seal passwords. No tool or command accepts or returns content, but that cannot stop an agent that reads a secret at its source. The instructions at `/llms.txt` come from the server, so an agent that follows them trusts it. See [MCP.md](MCP.md).
- **Compromised devices or browser extensions** on either side.
- **Copies outside CinderSeal.** The server deletes the ciphertext at the latest 16 minutes after the last view, which leaves time to repeat a failed download. Disk or VM snapshots can keep it longer. SSDs may keep deleted blocks.

- **A leaked link combined with a stolen database or a malicious server.** Password guessing then happens offline, slowed only by Argon2id, and the 10-attempt lock does not apply. Generated passwords (about 118 bits) resist this; short manual ones may not. That includes a personal password: `cinderseal` only checks its length.
- **Changed policy on a malicious server.** Expiry, view limits and access mode are enforced by the server, not by cryptography.

- **Browser history.** The full link, with its key, stays in the recipient's history and any history sync. The password does not.
- **Patient guessing on a leaked link.** 10 attempts in 15 minutes are about 28,800 in 30 days, and the seal does not burn. That is nothing against a generated password, but can be enough for a common word.
- **Guessing account passwords.** It is limited by address, not by account, there is no second factor, and failed logins are not recorded. Use long passwords. Visitors who share an address, such as an office, also share its limits.
- **Administrators.** They can make a login-only seal public, see the names of API tokens in the audit log, and take over accounts by resetting passwords, including those of other administrators.
- **Nuisance locking.** Someone with only the link of a seal can keep it locked by entering wrong passwords.

## What remains after burning

The salt and the hashes are cleared at once, and the ciphertext at the latest 16 minutes after the last view. Files are deleted, not overwritten. Label, size, times, view count and history stay for 30 days, and audit entries, with user names, seal IDs and token names, for 90 days.

## What the server knows

Creator, label (not encrypted), access mode, creation and expiry time, approximate total size, view count and burn reason. Reverse proxies may log IP addresses and seal IDs.
Anyone can see the version of the server, and whether setup is pending and registration is open.
CinderSeal does not store recipient IP addresses in its database. It uses them in memory for rate limiting.
