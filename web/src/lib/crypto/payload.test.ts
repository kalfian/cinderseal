// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { decodePayload, encodePayload, sanitizeFileName } from './payload'
import type { SealContent } from './types'

const invalid = expect.objectContaining({ name: 'SealCryptoError', code: 'invalid_content' })
const utf8 = new TextEncoder()

function build(manifest: unknown, body: Uint8Array = new Uint8Array(0), length?: number): Uint8Array<ArrayBuffer> {
  const json = manifest instanceof Uint8Array ? manifest : utf8.encode(typeof manifest === 'string' ? manifest : JSON.stringify(manifest))
  const used = 4 + json.length + body.length
  const out = new Uint8Array(length ?? Math.ceil(used / 1024) * 1024)
  new DataView(out.buffer).setUint32(0, json.length)
  out.set(json, 4)
  out.set(body, 4 + json.length)
  return out
}

async function roundTrip(content: SealContent) {
  const result = decodePayload(await encodePayload(content))
  return {
    text: result.text,
    files: await Promise.all(result.files.map(async (f) => [f.name, [...new Uint8Array(await f.arrayBuffer())]])),
  }
}

describe('round trips', () => {
  const file = (name: string, ...bytes: number[]) => new File([new Uint8Array(bytes)], name)

  it.each<[string, SealContent, unknown[]]>([
    ['text only', { text: 'h\u00e9llo \u{1F511}\0', files: [] }, []],
    ['files only', { text: '', files: [file('a', 0, 0), file('b', 255)] }, [['a', [0, 0]], ['b', [255]]]],
    ['text, an empty file and a file', { text: 'x', files: [file('e'), file('f', 9)] }, [['e', []], ['f', [9]]]],
    ['unicode names', { text: '', files: [file('r\u00e9sum\u00e9 \u5c65\u6b74 \u{1F469}\u200d\u{1F4BB}.pdf', 1)] }, [['r\u00e9sum\u00e9 \u5c65\u6b74 \u{1F469}\u200d\u{1F4BB}.pdf', [1]]]],
    ['a 255-character name', { text: '', files: [file('n'.repeat(255), 1)] }, [['n'.repeat(255), [1]]]],
    ['nothing', { text: '', files: [] }, []],
  ])('keeps %s', async (_name, content, files) => {
    expect(await roundTrip(content)).toEqual({ text: content.text, files })
  })

  it('keeps 10 files in order and refuses 11', async () => {
    const files = Array.from({ length: 11 }, (_, i) => file(`f${i}`, i))
    expect((await roundTrip({ text: '', files: files.slice(0, 10) })).files).toEqual(
      Array.from({ length: 10 }, (_, i) => [`f${i}`, [i]]),
    )
    await expect(encodePayload({ text: '', files })).rejects.toEqual(invalid)
  })

  it('refuses a name longer than 255 characters', async () => {
    await expect(encodePayload({ text: '', files: [file('n'.repeat(256))] })).rejects.toEqual(invalid)
  })

  it('keeps a multi-chunk file intact', async () => {
    const bytes = Uint8Array.from({ length: 300_000 }, (_, i) => (i * 31) % 251)
    const { files } = decodePayload(await encodePayload({ text: 't', files: [new File([bytes], 'big')] }))
    expect(Buffer.compare(new Uint8Array(await files[0]!.arrayBuffer()), bytes)).toBe(0)
  })

  it('reports an unreadable or changed file', async () => {
    for (const size of [1, 3]) {
      const changed = file('a', 1, 2)
      Object.defineProperty(changed, 'size', { value: size })
      await expect(encodePayload({ text: '', files: [changed] })).rejects.toEqual(invalid)
    }
  })

  it.each([
    [1023, 1024],
    [1024, 1024],
    [1025, 2048],
  ])('pads %i bytes to %i', async (used, padded) => {
    // The text length has 3 digits in every case, so the manifest size does not change.
    const overhead = 4 + JSON.stringify({ v: 1, textLength: 900, files: [] }).length
    const text = 'x'.repeat(used - overhead)
    const encoded = await encodePayload({ text, files: [] })
    expect(encoded.length).toBe(padded)
    expect(decodePayload(encoded).text).toBe(text)
  })
})

describe('untrusted payloads', () => {
  const ok = { name: 'a', type: '', size: 0 }

  it('accepts the baseline the cases below break', () => {
    expect(decodePayload(build({ v: 1, textLength: 1, files: [ok] }, utf8.encode('x'))).text).toBe('x')
  })

  it.each<[string, unknown]>([
    ['not JSON', '{'],
    ['null', null],
    ['an array', []],
    ['another version', { v: 2, textLength: 0, files: [] }],
    ['a missing field', { v: 1, files: [] }],
    ['an unknown field', { v: 1, textLength: 0, files: [], extra: 1 }],
    ['a negative length', { v: 1, textLength: -1, files: [] }],
    ['a fractional length', { v: 1, textLength: 0.5, files: [] }],
    ['a string length', { v: 1, textLength: '0', files: [] }],
    ['an unsafe integer', { v: 1, textLength: 2 ** 53, files: [] }],
    ['a text length past the end', { v: 1, textLength: 5000, files: [] }],
    ['files that are not an array', { v: 1, textLength: 0, files: {} }],
    ['a null file', { v: 1, textLength: 0, files: [null] }],
    ['a file without a type', { v: 1, textLength: 0, files: [{ name: 'a', size: 0 }] }],
    ['a numeric name', { v: 1, textLength: 0, files: [{ ...ok, name: 1 }] }],
    ['a long name', { v: 1, textLength: 0, files: [{ ...ok, name: 'n'.repeat(256) }] }],
    ['a numeric type', { v: 1, textLength: 0, files: [{ ...ok, type: 1 }] }],
    ['a negative size', { v: 1, textLength: 0, files: [{ ...ok, size: -1 }] }],
    ['a size past the end', { v: 1, textLength: 0, files: [{ ...ok, size: 5000 }] }],
    ['sizes that only add up past the end', { v: 1, textLength: 600, files: [{ ...ok, size: 600 }] }],
    ['11 files', { v: 1, textLength: 0, files: Array(11).fill(ok) }],
    ['invalid UTF-8 in the manifest', new Uint8Array([0x22, 0xff, 0x22])],
  ])('rejects a manifest with %s', (_name, manifest) => {
    expect(() => decodePayload(build(manifest))).toThrow(invalid)
  })

  it('rejects invalid UTF-8 text', () => {
    expect(() => decodePayload(build({ v: 1, textLength: 1, files: [] }, new Uint8Array([0xff])))).toThrow(invalid)
  })

  it('rejects bad lengths and padding', () => {
    const manifest = { v: 1, textLength: 0, files: [] }
    const none = new Uint8Array(0)
    expect(() => decodePayload(none)).toThrow(invalid)
    expect(() => decodePayload(build(manifest, none, 1000))).toThrow(invalid)
    expect(() => decodePayload(build(manifest, none, 2048))).toThrow(invalid)
    for (const position of [100, 1023]) {
      const dirty = build(manifest)
      dirty[position] = 1
      expect(() => decodePayload(dirty)).toThrow(invalid)
    }
    for (const length of [1021, 0xffffffff]) {
      const lying = build(manifest)
      new DataView(lying.buffer).setUint32(0, length)
      expect(() => decodePayload(lying)).toThrow(invalid)
    }
  })

  it('returns sanitized names', () => {
    const { files } = decodePayload(build({ v: 1, textLength: 0, files: [{ ...ok, name: '../a\u202efdp.exe' }] }))
    expect(files[0]!.name).toBe('.._afdp.exe')
  })
})

describe('sanitizeFileName', () => {
  it.each([
    ['report.pdf', 'report.pdf'],
    ['.env', '.env'],
    ['../../etc/passwd', '.._.._etc_passwd'],
    ['C:\\x\\y.txt', 'C:_x_y.txt'],
    ['a\u0000\n\r\t\u007f\u0085\u2028\u2029b', 'ab'],
    ['\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069\u200e\u200f\u061cx', 'x'],
    ['a\ud800b', 'a_b'],
    ['', 'file'],
    ['   ', 'file'],
    ['.', 'file'],
    ['..', 'file'],
    [' .\u202e. ', 'file'],
  ])('%j becomes %j', (input, expected) => {
    expect(sanitizeFileName(input)).toBe(expected)
  })
})
