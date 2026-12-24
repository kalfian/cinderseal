# Cryptography (version 1)

All encryption and decryption happens in the browser. Every value below is normative; changing one requires a new crypto version.

## Inputs

| Name | Value |
|---|---|
| `linkKey` | 32 random bytes, carried only in the link fragment as unpadded base64url |
| `salt` | 16 random bytes, stored by the server |
| `password` | Seal password, Unicode NFC, UTF-8. Minimum 8 characters |
| `iv` | 12 random bytes, fresh for each encryption |

Link format: `<base URL>/s/<id>#<linkKey>`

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

Parsers must check every length against the actual data and reject anything inconsistent. The limit is 10 files, each name at most 255 characters. Text plus file bytes count toward the seal size limit; the server allows 65536 bytes of overhead on the blob.
