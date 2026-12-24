# CinderSeal

**Seal it, share it, burn it.**

CinderSeal is a self-hosted app for sharing sensitive text and files, end-to-end encrypted, with burn rules you set for each share.

> [!WARNING]
> CinderSeal is in the design stage. There is no usable release yet, and everything below describes the planned behavior.

## Planned features

- **End-to-end encryption:** text, files and file names are encrypted in your browser before upload. The server only stores ciphertext.
- **Keys stay out of requests:** the decryption key lives in the link's `#fragment`, which browsers don't send to the server.
- **Burn rules per share:** burn after a number of views, after a set time, or whichever comes first.
- **Optional password:** extra protection if a link leaks.
- **Self-hosted:** run it on your own server.

## Security limits

- Anyone with the full link can open a share, unless it also has a password.
- Recipients can copy or screenshot what they open. Burning only removes the server's copy.
- The server delivers the web app. Someone who takes control of the server could change that code to steal keys.

## License

[AGPL-3.0](LICENSE)
