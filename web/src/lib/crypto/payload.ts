import { SealCryptoError, type SealContent } from './types'

const PAD_BLOCK = 1024
const MAX_FILES = 10
/** In UTF-16 code units, the unit of String.length. */
const MAX_NAME_LENGTH = 255
/** The server allows 65536 bytes on top of text and files, so no valid manifest is larger. */
const MAX_MANIFEST_BYTES = 65536

interface ManifestFile {
  name: string
  type: string
  size: number
}

interface Manifest {
  v: 1
  textLength: number
  files: ManifestFile[]
}

const utf8 = new TextEncoder()

function invalid(message: string): never {
  throw new SealCryptoError('invalid_content', message)
}

function paddedLength(length: number): number {
  return Math.ceil(length / PAD_BLOCK) * PAD_BLOCK
}

/** Rejects content that cannot be sealed, before any expensive work. */
export function checkContent({ files }: SealContent): void {
  if (files.length > MAX_FILES) invalid('Too many files')
  if (files.some((file) => file.name.length > MAX_NAME_LENGTH)) invalid('File name too long')
}

/** Streams a file into place, so a large file never exists twice in memory. */
async function readInto(file: File, target: Uint8Array): Promise<void> {
  let offset = 0
  try {
    const reader = file.stream().getReader()
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      target.set(value, offset)
      offset += value.length
    }
  } catch {
    // Also reached when the file on disk changed, or was removed, after it was picked.
    invalid('Could not read file')
  }
  if (offset !== target.length) invalid('File changed while reading')
}

export async function encodePayload(content: SealContent): Promise<Uint8Array<ArrayBuffer>> {
  checkContent(content)
  const text = utf8.encode(content.text)
  const files = [...content.files]
  const manifest: Manifest = {
    v: 1,
    textLength: text.length,
    files: files.map(({ name, type, size }) => ({ name, type, size })),
  }
  const manifestBytes = utf8.encode(JSON.stringify(manifest))
  if (manifestBytes.length > MAX_MANIFEST_BYTES) invalid('Manifest too large')

  const fileBytes = manifest.files.reduce((sum, file) => sum + file.size, 0)
  const out = new Uint8Array(paddedLength(4 + manifestBytes.length + text.length + fileBytes))
  new DataView(out.buffer).setUint32(0, manifestBytes.length)
  let offset = 4
  out.set(manifestBytes, offset)
  offset += manifestBytes.length
  out.set(text, offset)
  offset += text.length
  for (const file of files) {
    await readInto(file, out.subarray(offset, offset + file.size))
    offset += file.size
  }
  return out
}

function hasExactKeys(value: unknown, keys: string[]): value is Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) return false
  return Object.keys(value).length === keys.length && keys.every((key) => Object.hasOwn(value, key))
}

function isSize(value: unknown): value is number {
  return Number.isSafeInteger(value) && (value as number) >= 0
}

function isManifestFile(value: unknown): value is ManifestFile {
  return (
    hasExactKeys(value, ['name', 'type', 'size']) &&
    typeof value.name === 'string' &&
    value.name.length <= MAX_NAME_LENGTH &&
    typeof value.type === 'string' &&
    isSize(value.size)
  )
}

function isManifest(value: unknown): value is Manifest {
  return (
    hasExactKeys(value, ['v', 'textLength', 'files']) &&
    value.v === 1 &&
    isSize(value.textLength) &&
    Array.isArray(value.files) &&
    value.files.length <= MAX_FILES &&
    value.files.every(isManifestFile)
  )
}

function decodeUtf8(bytes: Uint8Array): string {
  try {
    // ignoreBOM keeps a leading U+FEFF; the default would silently drop it.
    return new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes)
  } catch {
    return invalid('Invalid UTF-8')
  }
}

function parseManifest(bytes: Uint8Array): Manifest {
  const json = decodeUtf8(bytes)
  let value: unknown
  try {
    value = JSON.parse(json)
  } catch {
    invalid('Manifest is not JSON')
  }
  return isManifest(value) ? value : invalid('Malformed manifest')
}

/**
 * Makes a sender-chosen name safe to show and to download: no path separators, no control, line-break
 * or bidirectional override characters (which can disguise an extension), never empty, "." or "..".
 */
export function sanitizeFileName(name: string): string {
  const clean = name
    .replace(/[\p{Cc}\p{Zl}\p{Zp}\p{Bidi_Control}]/gu, '')
    .replace(/[/\\\p{Surrogate}]/gu, '_')
    .trim()
  return clean === '' || clean === '.' || clean === '..' ? 'file' : clean
}

/** Parses decrypted data, which is untrusted: whoever created the seal controls every byte. */
export function decodePayload(plaintext: Uint8Array<ArrayBuffer>): SealContent {
  const total = plaintext.length
  if (total === 0 || total % PAD_BLOCK !== 0) invalid('Bad payload length')

  let offset = 0
  const take = (length: number): Uint8Array<ArrayBuffer> => {
    if (length > total - offset) invalid('Length exceeds the payload')
    offset += length
    return plaintext.subarray(offset - length, offset)
  }

  const manifestLength = new DataView(plaintext.buffer, plaintext.byteOffset, total).getUint32(0)
  take(4)
  if (manifestLength > MAX_MANIFEST_BYTES) invalid('Manifest too large')
  const manifest = parseManifest(take(manifestLength))
  const textBytes = take(manifest.textLength)
  const fileParts = manifest.files.map((file) => take(file.size))

  if (paddedLength(offset) !== total) invalid('Bad padding length')
  if (plaintext.subarray(offset).some((byte) => byte !== 0)) invalid('Bad padding')

  return {
    text: decodeUtf8(textBytes),
    // The sender's type is ignored: a generic type can never render as active content.
    files: manifest.files.map(
      (file, i) => new File([fileParts[i]!], sanitizeFileName(file.name), { type: 'application/octet-stream' }),
    ),
  }
}
