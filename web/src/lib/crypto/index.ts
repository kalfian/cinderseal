import { fromBase64Url, toBase64Url } from './encoding'
import { hashToBase64Url, LINK_KEY_BYTES, linkProofBytes, parseLinkKey, parseSalt, SALT_BYTES, sealKeys } from './keys'
import { checkContent, decodePayload, encodePayload } from './payload'
import { SealCryptoError, type DerivedKeys, type EncryptedSeal, type SealContent } from './types'

export { generatePassword } from './password'
export { SealCryptoError } from './types'
export type { DerivedKeys, EncryptedSeal, SealContent, SealCryptoErrorCode } from './types'

const MIN_PASSWORD_LENGTH = 8
const IV_BYTES = 12
const AAD_PREFIX = new TextEncoder().encode('cinderseal/v1')

function gcmParams(iv: Uint8Array<ArrayBuffer>, salt: Uint8Array<ArrayBuffer>): AesGcmParams {
  const additionalData = new Uint8Array(AAD_PREFIX.length + salt.length)
  additionalData.set(AAD_PREFIX)
  additionalData.set(salt, AAD_PREFIX.length)
  return { name: 'AES-GCM', iv, additionalData, tagLength: 128 }
}

export function isValidLinkKey(value: string): boolean {
  return fromBase64Url(value, LINK_KEY_BYTES) !== null
}

/** Encrypts text and files under a fresh link key, salt and IV. The password must have at least 8 characters. */
export async function encryptSeal(content: SealContent, password: string): Promise<EncryptedSeal> {
  // Spreading counts code points, so an emoji is one character.
  if ([...password.normalize('NFC')].length < MIN_PASSWORD_LENGTH) throw new SealCryptoError('invalid_password')
  checkContent(content)

  const linkKey = crypto.getRandomValues(new Uint8Array(LINK_KEY_BYTES))
  const salt = crypto.getRandomValues(new Uint8Array(SALT_BYTES))
  const iv = crypto.getRandomValues(new Uint8Array(IV_BYTES))

  const { openToken, encKey } = await sealKeys(linkKey, password, salt)
  const ciphertext = await crypto.subtle.encrypt(gcmParams(iv, salt), encKey, await encodePayload(content))
  return {
    linkKey: toBase64Url(linkKey),
    salt: toBase64Url(salt),
    linkProofHash: await hashToBase64Url(await linkProofBytes(linkKey)),
    openTokenHash: await hashToBase64Url(openToken),
    blob: new Blob([iv, ciphertext], { type: 'application/octet-stream' }),
  }
}

/** Proof of holding the link, sent raw (base64url) when opening a seal. */
export async function deriveLinkProof(linkKey: string): Promise<string> {
  return toBase64Url(await linkProofBytes(parseLinkKey(linkKey)))
}

/** Derives the open token for the server and the key for decryptSeal. Slow on purpose (Argon2id). */
export async function deriveKeys(linkKey: string, password: string, salt: string): Promise<DerivedKeys> {
  const { openToken, encKey } = await sealKeys(parseLinkKey(linkKey), password, parseSalt(salt))
  return { openToken: toBase64Url(openToken), encKey }
}

export async function decryptSeal(blob: ArrayBuffer, encKey: CryptoKey, salt: string): Promise<SealContent> {
  const saltBytes = parseSalt(salt)
  if (blob.byteLength < IV_BYTES) throw new SealCryptoError('decrypt_failed')
  let plaintext: ArrayBuffer
  try {
    plaintext = await crypto.subtle.decrypt(
      gcmParams(new Uint8Array(blob, 0, IV_BYTES), saltBytes),
      encKey,
      new Uint8Array(blob, IV_BYTES),
    )
  } catch (error) {
    // OperationError covers a failed tag check and data shorter than a tag. Anything else is a caller bug.
    if (error instanceof Error && error.name === 'OperationError') throw new SealCryptoError('decrypt_failed')
    throw error
  }
  return decodePayload(new Uint8Array(plaintext))
}
