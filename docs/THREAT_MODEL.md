# Threat model

CinderSeal has not had an independent security audit.

## Protected against

| Situation | Protection |
|---|---|
| Stolen database, disk or backup | Contents and file names are ciphertext. Decryption needs the link key and the password |
| Leaked link without the password | The password is still required. The server locks a seal for 15 minutes after 10 wrong attempts |
| Leaked one-view link that holds the password | The server opens it once. If someone else was first, the recipient finds the seal burned and knows to replace the secret |
| Leaked password | Useless without the link |
| Link-preview bots | Viewing the page does not use up a view. The fragment is not sent in requests |
| Curious administrator using the admin panel | The panel shows metadata only. No contents, file names or labels. An administrator can still reset a user's password, sign in as that user and read labels; the user would notice the changed password |
| Guessing seal IDs | IDs are 128-bit random. Unknown, burned and unproven seals give the same response |

## Not protected against

- **A server that is actively malicious.** It delivers the JavaScript, so whoever controls it can replace the code and steal keys and passwords from later visits. It can also ignore burn rules.
- **Someone with both link and password.** Send them through different channels.
- **A one-view link before it is opened.** It holds the key and the password, so whoever sees it first can open the seal. Login-only seals also need an account.
- **A one-view link together with a copy of the ciphertext**, even after the seal burned. The link is then all it takes to decrypt: no password has to be guessed. Copies can come from the server's disk, a snapshot, or a malicious server. An AI provider keeps the link with the conversation, so use a separate password if you do not trust it and the server both.
- **Recipients.** They can copy, screenshot or save what they open.
- **AI agents using the MCP server.** Their provider sees links and seal passwords. No tool or command accepts or returns content, but that cannot stop an agent that reads a secret at its source. The instructions at `/llms.txt` come from the server, so an agent that follows them trusts it. See [MCP.md](MCP.md).
- **Compromised devices or browser extensions** on either side.
- **Copies outside CinderSeal.** The server deletes the ciphertext at the latest 15 minutes after the last view, which leaves time to repeat a failed download. Disk or VM snapshots can keep it longer. SSDs may keep deleted blocks.

- **A leaked link combined with a stolen database or a malicious server.** Password guessing then happens offline, slowed only by Argon2id, and the 10-attempt lock does not apply. Generated passwords (about 118 bits) resist this; short manual ones may not.
- **Changed policy on a malicious server.** Expiry, view limits and access mode are enforced by the server, not by cryptography.

- **Browser history.** The full link, with its key, stays in the recipient's history and any history sync. A password typed by hand does not. One that a one-view link holds is removed from the address bar once the seal is open, but the browser may have recorded the link before that.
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
