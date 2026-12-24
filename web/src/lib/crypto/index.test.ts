// @vitest-environment node
// Node's own Blob, File, TextEncoder and Web Crypto share one realm; jsdom mixes two.
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { fromBase64Url, toBase64Url } from './encoding'
import * as api from './index'
import { derivePasswordKey } from './kdf'
import { VECTOR } from './vectors.fixture'

const { decryptSeal, deriveKeys, deriveLinkProof, encryptSeal, isValidLinkKey } = api

const PASSWORD = 'correct horse'
const hex = (value: string) => new Uint8Array(Buffer.from(value, 'hex'))
const vectorBlob = () => new Uint8Array(Buffer.from(VECTOR.blobBase64, 'base64'))
const bytesOf = async (blob: Blob) => new Uint8Array(await blob.arrayBuffer())
const code = (expected: string) => expect.objectContaining({ name: 'SealCryptoError', code: expected })

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('known answers', () => {
  let keys: api.DerivedKeys
  beforeAll(async () => {
    keys = await deriveKeys(VECTOR.linkKey, VECTOR.password, VECTOR.salt)
  })

  it('derives the password key', async () => {
    const password = new TextEncoder().encode(VECTOR.password.normalize('NFC'))
    const pwKey = await derivePasswordKey(password, fromBase64Url(VECTOR.salt, 16)!)
    expect(Buffer.from(pwKey).toString('hex')).toBe(VECTOR.pwKey)
  })

  it('derives the link proof and open token', async () => {
    expect(await deriveLinkProof(VECTOR.linkKey)).toBe(VECTOR.linkProof)
    expect(keys.openToken).toBe(VECTOR.openToken)
  })

  it('derives the encryption key, which cannot be exported', async () => {
    const reference = await crypto.subtle.importKey('raw', hex(VECTOR.encKey), 'AES-GCM', false, ['encrypt'])
    const params = { name: 'AES-GCM', iv: new Uint8Array(12) }
    const data = new Uint8Array(32)
    expect(await crypto.subtle.encrypt(params, keys.encKey, data)).toEqual(
      await crypto.subtle.encrypt(params, reference, data),
    )
    expect(keys.encKey.extractable).toBe(false)
    await expect(crypto.subtle.exportKey('raw', keys.encKey)).rejects.toThrow()
  })

  it('decrypts the fixed blob', async () => {
    const { text, files } = await decryptSeal(vectorBlob().buffer, keys.encKey, VECTOR.salt)
    expect(text).toBe(VECTOR.text)
    expect(files.map((file) => file.name)).toEqual([VECTOR.file.name])
    expect([...(await bytesOf(files[0]!))]).toEqual(VECTOR.file.bytes)
  })

  it('encrypts to exactly the fixed blob and hashes when the random values are fixed', async () => {
    const fixed = new Map([
      [32, fromBase64Url(VECTOR.linkKey, 32)!],
      [16, fromBase64Url(VECTOR.salt, 16)!],
      [12, hex(VECTOR.iv)],
    ])
    vi.spyOn(crypto, 'getRandomValues').mockImplementation((array) => {
      const target = array as unknown as Uint8Array
      target.set(fixed.get(target.length)!)
      return array
    })
    const { name, type, bytes } = VECTOR.file
    const seal = await encryptSeal(
      { text: VECTOR.text, files: [new File([new Uint8Array(bytes)], name, { type })] },
      VECTOR.password,
    )
    expect(seal).toMatchObject({
      linkKey: VECTOR.linkKey,
      salt: VECTOR.salt,
      linkProofHash: VECTOR.linkProofHash,
      openTokenHash: VECTOR.openTokenHash,
    })
    expect(Buffer.from(await bytesOf(seal.blob)).toString('base64')).toBe(VECTOR.blobBase64)
  })

  it('rejects a flipped bit in the IV, ciphertext or tag, and truncation', async () => {
    const original = vectorBlob()
    for (const position of [0, 11, 12, 500, original.length - 17, original.length - 16, original.length - 1]) {
      const tampered = original.slice()
      tampered[position]! ^= 1
      await expect(decryptSeal(tampered.buffer, keys.encKey, VECTOR.salt)).rejects.toEqual(code('decrypt_failed'))
    }
    for (const length of [0, 11, 12, 27, 28, original.length - 1]) {
      const short = original.slice(0, length)
      await expect(decryptSeal(short.buffer, keys.encKey, VECTOR.salt)).rejects.toEqual(code('decrypt_failed'))
    }
  })

  it('authenticates the salt as additional data', async () => {
    const other = toBase64Url(new Uint8Array(16))
    await expect(decryptSeal(vectorBlob().buffer, keys.encKey, other)).rejects.toEqual(code('decrypt_failed'))
  })

  it('rejects a wrong password, link key or salt', async () => {
    const other = toBase64Url(new Uint8Array(32))
    const otherSalt = toBase64Url(new Uint8Array(16))
    const attempts = [
      await deriveKeys(VECTOR.linkKey, `${VECTOR.password}x`, VECTOR.salt),
      await deriveKeys(other, VECTOR.password, VECTOR.salt),
      await deriveKeys(VECTOR.linkKey, VECTOR.password, otherSalt),
    ]
    for (const wrong of attempts) {
      expect(wrong.openToken).not.toBe(VECTOR.openToken)
      await expect(decryptSeal(vectorBlob().buffer, wrong.encKey, VECTOR.salt)).rejects.toEqual(code('decrypt_failed'))
    }
  })

  it('reports authenticated but malformed content as invalid_content', async () => {
    const iv = new Uint8Array(12)
    const aad = Buffer.concat([Buffer.from('cinderseal/v1'), fromBase64Url(VECTOR.salt, 16)!])
    const params = { name: 'AES-GCM', iv, additionalData: new Uint8Array(aad) }
    const ciphertext = await crypto.subtle.encrypt(params, keys.encKey, new Uint8Array(1024))
    const blob = await new Blob([iv, ciphertext]).arrayBuffer()
    await expect(decryptSeal(blob, keys.encKey, VECTOR.salt)).rejects.toEqual(code('invalid_content'))
  })
})

describe('encryptSeal', () => {
  it('round-trips through the public API with fresh random values each time', async () => {
    const content = { text: '\uFEFFsecret \u{1F511}', files: [new File([], 'empty'), new File(['<script>'], 'a.html', { type: 'text/html' })] }
    const [a, b] = [await encryptSeal(content, PASSWORD), await encryptSeal(content, PASSWORD)]
    const [blobA, blobB] = [await bytesOf(a.blob), await bytesOf(b.blob)]

    expect(a.linkKey).not.toBe(b.linkKey)
    expect(a.salt).not.toBe(b.salt)
    expect(blobA.slice(0, 12)).not.toEqual(blobB.slice(0, 12))

    const { encKey } = await deriveKeys(a.linkKey, PASSWORD, a.salt)
    const { text, files } = await decryptSeal(blobA.buffer, encKey, a.salt)
    expect(text).toBe(content.text)
    expect(files.map(({ name, size, type }) => ({ name, size, type }))).toEqual([
      { name: 'empty', size: 0, type: 'application/octet-stream' },
      { name: 'a.html', size: 8, type: 'application/octet-stream' },
    ])
    expect(await files[1]!.text()).toBe('<script>')
  })

  it('requires 8 code points after NFC normalization', async () => {
    const content = { text: 'x', files: [] }
    for (const password of ['', '1234567', '\u{1F511}'.repeat(7), 'e\u0301'.repeat(7)]) {
      await expect(encryptSeal(content, password)).rejects.toEqual(code('invalid_password'))
    }
    await expect(encryptSeal(content, '\u{1F511}'.repeat(8))).resolves.toBeDefined()
  })
})

describe('input validation', () => {
  it('accepts only canonical 32-byte base64url link keys', async () => {
    const valid = VECTOR.linkKey
    expect(isValidLinkKey(valid)).toBe(true)
    const malformed = ['', valid.slice(1), `${valid}A`, `${valid}=`, `${valid.slice(0, -1)}9`, `+${valid.slice(1)}`, ` ${valid.slice(1)}`]
    for (const value of malformed) {
      expect(isValidLinkKey(value), value).toBe(false)
      await expect(deriveLinkProof(value)).rejects.toEqual(code('invalid_link'))
      await expect(deriveKeys(value, PASSWORD, VECTOR.salt)).rejects.toEqual(code('invalid_link'))
    }
  })

  it('rejects a malformed salt and an empty password', async () => {
    await expect(deriveKeys(VECTOR.linkKey, PASSWORD, 'short')).rejects.toEqual(code('invalid_content'))
    await expect(deriveKeys(VECTOR.linkKey, '', VECTOR.salt)).rejects.toEqual(code('invalid_password'))
  })

  it('encodes every byte value reversibly', () => {
    const all = Uint8Array.from({ length: 256 }, (_, i) => i)
    expect(toBase64Url(all)).toBe(Buffer.from(all).toString('base64url'))
    expect(fromBase64Url(toBase64Url(all), 256)).toEqual(all)
  })
})

describe('key derivation worker', () => {
  class FakeWorker {
    static last: FakeWorker
    static react: (worker: FakeWorker) => void
    onmessage?: (event: { data: unknown }) => void
    onerror?: (event: { message: string }) => void
    onmessageerror?: () => void
    terminate = vi.fn()
    constructor(
      readonly url: URL,
      readonly options: WorkerOptions,
    ) {
      FakeWorker.last = this
    }
    postMessage() {
      queueMicrotask(() => FakeWorker.react(this))
    }
  }
  const run = (react: (worker: FakeWorker) => void) => {
    FakeWorker.react = react
    vi.stubGlobal('Worker', FakeWorker)
    return derivePasswordKey(new Uint8Array(8), new Uint8Array(16))
  }

  it('returns the hash from a module worker and terminates it', async () => {
    const hash = new Uint8Array(32).fill(7)
    expect(await run((worker) => worker.onmessage?.({ data: { hash } }))).toBe(hash)
    expect(FakeWorker.last.options).toEqual({ type: 'module' })
    expect(FakeWorker.last.terminate).toHaveBeenCalledOnce()
  })

  it.each<[string, (worker: FakeWorker) => void]>([
    ['reported error', (worker) => worker.onmessage?.({ data: { error: 'out of memory' } })],
    ['load failure', (worker) => worker.onerror?.({ message: '' })],
    ['unreadable message', (worker) => worker.onmessageerror?.()],
  ])('rejects on a %s instead of falling back', async (_name, react) => {
    await expect(run(react)).rejects.toThrow(/^Key derivation/)
    expect(FakeWorker.last.terminate).toHaveBeenCalledOnce()
  })
})
