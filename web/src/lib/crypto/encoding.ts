const ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_'

/** Encodes short values (keys, salts, hashes) as unpadded base64url. */
export function toBase64Url(bytes: Uint8Array): string {
  return btoa(String.fromCharCode(...bytes))
    .replaceAll('+', '-')
    .replaceAll('/', '_')
    .replaceAll('=', '')
}

/**
 * Decodes unpadded base64url that must hold exactly `length` bytes. Returns null for anything else,
 * including non-canonical input (unused trailing bits set), so each value has one valid spelling.
 */
export function fromBase64Url(value: string, length: number): Uint8Array<ArrayBuffer> | null {
  if (typeof value !== 'string' || value.length !== Math.ceil((length * 8) / 6)) return null
  const out = new Uint8Array(length)
  let bits = 0
  let bitCount = 0
  let offset = 0
  for (const char of value) {
    const index = ALPHABET.indexOf(char)
    if (index < 0) return null
    bits = (bits << 6) | index
    bitCount += 6
    if (bitCount >= 8) {
      bitCount -= 8
      out[offset++] = bits >> bitCount
      bits &= (1 << bitCount) - 1
    }
  }
  return bits === 0 ? out : null
}
