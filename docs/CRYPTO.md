# Cryptography (version 1)

All encryption and decryption happens in the browser. Every value below is normative; changing one requires a new crypto version.

## Inputs

| Name | Value |
|---|---|
| `linkKey` | 32 random bytes, carried only in the link fragment as unpadded base64url |
| `salt` | 16 random bytes, stored by the server |
| `password` | Seal password, Unicode NFC, UTF-8. Minimum 8 characters |
| `iv` | 12 random bytes, fresh for each encryption |

Salts, proofs, tokens, hashes and the link key are transported as canonical, unpadded base64url. Password length counts Unicode code points after NFC normalization.

Link format: `<base URL>/s/<id>#<linkKey>`

A seal created for exactly one view may instead get a link that opens it alone: `<base URL>/s/<id>#<linkKey>.<password>`, with the password percent-encoded. Clients must not offer it for other seals, because a leaked link would keep working. For the same reason the server never raises a view limit of 1, and clients only use a password from a link while exactly one view remains. After opening, web clients remove it from the address bar. The password must never go into the query or path, which reach the server.

## Key schedule

```
pwKey     = Argon2id(password, salt, m = 65536 KiB, t = 3, p = 1, length = 32)
linkProof = HKDF-SHA256(ikm = linkKey,          salt = empty, info = "cinderseal/v1/link", length = 32)
encKey    = HKDF-SHA256(ikm = linkKey || pwKey, salt = salt,  info = "cinderseal/v1/enc",  length = 32)
openToken = HKDF-SHA256(ikm = linkKey || pwKey, salt = salt,  info = "cinderseal/v1/open", length = 32)
```

When creating a seal, the client sends `SHA-256(linkProof)` and `SHA-256(openToken)`. When opening one, it sends the raw 32-byte values and the server compares hashes in constant time.

- `linkProof` shows that the caller has the link. Without it the server reveals nothing, and wrong-password attempts are not counted.
- `openToken` shows that the caller has the link and the password. It does not reveal `encKey`.
- `linkKey` has 256 bits of entropy, so a stolen database alone does not allow password guessing.

## Payload

All text and files go into one ciphertext, so the server sees neither names nor the number of files.

```
plaintext = uint32be(manifestLength) || manifest (UTF-8 JSON) || text (UTF-8) || file1 || file2 ... || zero padding
manifest  = {"v":1,"textLength":<bytes>,"files":[{"name":"...","type":"...","size":<bytes>}]}
```

Zero padding rounds the plaintext up to a multiple of 1024 bytes.

```
blob = iv || AES-256-GCM(encKey, iv, plaintext, aad = "cinderseal/v1" || salt)   // 16-byte tag appended
```

Decrypted data is untrusted: the creator controls every byte. Parsers must check every length against the actual data and reject unknown manifest fields, non-minimal or non-zero padding, and invalid UTF-8. The limits are 10 files, 255 UTF-16 code units per name and 65536 bytes for the manifest. File names are sanitized and the declared type is ignored on download. Text plus file bytes count toward the seal size limit; the server allows 65536 bytes of overhead on the blob.

Clients must refuse any `cryptoVersion` other than 1.

## Known properties

- Only the version and salt are authenticated. Expiry, view limit and access mode are server policy, not cryptographic guarantees.
- AES-GCM is not key-committing. A malicious creator could build a blob that opens differently under two passwords.
- Padding hides the exact size of short texts, not of large files.
