import { fromBase64Url, toBase64Url } from './encoding'
import { derivePasswordKey } from './kdf'
import { SealCryptoError } from './types'

export const LINK_KEY_BYTES = 32
export const SALT_BYTES = 16

const utf8 = new TextEncoder()

export function parseLinkKey(value: string): Uint8Array<ArrayBuffer> {
  const bytes = fromBase64Url(value, LINK_KEY_BYTES)
  if (!bytes) throw new SealCryptoError('invalid_link')
  return bytes
}

export function parseSalt(value: string): Uint8Array<ArrayBuffer> {
  const bytes = fromBase64Url(value, SALT_BYTES)
  if (!bytes) throw new SealCryptoError('invalid_content', 'Malformed salt')
  return bytes
}

export async function sha256(bytes: Uint8Array<ArrayBuffer>): Promise<Uint8Array<ArrayBuffer>> {
  return new Uint8Array(await crypto.subtle.digest('SHA-256', bytes))
}

function importHkdf(ikm: Uint8Array<ArrayBuffer>): Promise<CryptoKey> {
  return crypto.subtle.importKey('raw', ikm, 'HKDF', false, ['deriveBits', 'deriveKey'])
}

function hkdf(salt: Uint8Array<ArrayBuffer>, info: string): HkdfParams {
  return { name: 'HKDF', hash: 'SHA-256', salt, info: utf8.encode(info) }
}

export async function linkProofBytes(linkKey: Uint8Array<ArrayBuffer>): Promise<Uint8Array<ArrayBuffer>> {
  const key = await importHkdf(linkKey)
  return new Uint8Array(await crypto.subtle.deriveBits(hkdf(new Uint8Array(0), 'cinderseal/v1/link'), key, 256))
}

export async function sealKeys(
  linkKey: Uint8Array<ArrayBuffer>,
  password: string,
  salt: Uint8Array<ArrayBuffer>,
): Promise<{ openToken: Uint8Array<ArrayBuffer>; encKey: CryptoKey }> {
  if (password === '') throw new SealCryptoError('invalid_password')
  const pwKey = await derivePasswordKey(utf8.encode(password.normalize('NFC')), salt)

  const ikm = new Uint8Array(LINK_KEY_BYTES + pwKey.length)
  ikm.set(linkKey)
  ikm.set(pwKey, LINK_KEY_BYTES)
  const master = await importHkdf(ikm)
  // Best effort: JavaScript cannot guarantee that no other copy remains in memory.
  ikm.fill(0)
  pwKey.fill(0)

  const [openToken, encKey] = await Promise.all([
    crypto.subtle.deriveBits(hkdf(salt, 'cinderseal/v1/open'), master, 256),
    crypto.subtle.deriveKey(
      hkdf(salt, 'cinderseal/v1/enc'),
      master,
      { name: 'AES-GCM', length: 256 },
      false,
      ['encrypt', 'decrypt'],
    ),
  ])
  return { openToken: new Uint8Array(openToken), encKey }
}

export async function hashToBase64Url(bytes: Uint8Array<ArrayBuffer>): Promise<string> {
  return toBase64Url(await sha256(bytes))
}
