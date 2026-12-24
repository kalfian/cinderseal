/** Lowercase letters and digits without the look-alikes 0/o and 1/l/i. */
const ALPHABET = 'abcdefghjkmnpqrstuvwxyz23456789'
const GROUPS = 6
const GROUP_LENGTH = 4

/**
 * Generates a password such as "k7mp-x2vd-9htq-c4rw-n8ej-b3ys".
 * Entropy: 24 characters from 31, 24 * log2(31) = 118.9 bits.
 */
export function generatePassword(): string {
  // Bytes from `limit` up are rejected: keeping them would favour the first letters of the alphabet.
  const limit = 256 - (256 % ALPHABET.length)
  const chars: string[] = []
  while (chars.length < GROUPS * GROUP_LENGTH) {
    for (const byte of crypto.getRandomValues(new Uint8Array(32))) {
      if (byte < limit && chars.length < GROUPS * GROUP_LENGTH) chars.push(ALPHABET.charAt(byte % ALPHABET.length))
    }
  }
  return Array.from({ length: GROUPS }, (_, i) => chars.slice(i * GROUP_LENGTH, (i + 1) * GROUP_LENGTH).join('')).join('-')
}
