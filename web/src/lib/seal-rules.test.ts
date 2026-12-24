import { describe, expect, it } from 'vitest'
import { status } from '../test/render'
import { addFiles, draftProblems, expirySeconds, parseWhole, viewLimit, type Draft } from './seal-rules'

const { limits } = status
const draft: Draft = {
  text: 'secret',
  files: [],
  label: '',
  expiry: '86400',
  expiryAmount: '3',
  expiryUnit: 'days',
  views: 'none',
  viewsAmount: '5',
}
const problems = (change: Partial<Draft>) => [...draftProblems({ ...draft, ...change }, limits)]
const file = (size: number, name = 'a.txt') => new File([new Uint8Array(size)], name)

describe('draftProblems', () => {
  it('accepts text or a file alone', () => {
    expect(problems({})).toEqual([])
    expect(problems({ text: '', files: [file(0)] })).toEqual([])
  })
  it('needs content', () => {
    expect(problems({ text: ' \n' })).toEqual(['empty'])
  })
  it('counts UTF-8 bytes of text plus files against the limit', () => {
    expect(problems({ text: 'é'.repeat(256), files: [file(512)] })).toEqual([])
    expect(problems({ text: 'é'.repeat(256), files: [file(513)] })).toEqual(['tooBig'])
  })
  it('limits the label', () => {
    expect(problems({ label: 'x'.repeat(100) })).toEqual([])
    expect(problems({ label: 'x'.repeat(101) })).toEqual(['label'])
  })
})

describe('expirySeconds', () => {
  const custom = (expiryAmount: string, expiryUnit: Draft['expiryUnit']) =>
    expirySeconds({ ...draft, expiry: 'custom', expiryAmount, expiryUnit }, limits)
  it('uses the preset', () => expect(expirySeconds(draft, limits)).toBe(86400))
  it('accepts 5 minutes to 30 days', () => {
    expect(custom('5', 'minutes')).toBe(300)
    expect(custom('30', 'days')).toBe(2592000)
  })
  it.each([
    ['4', 'minutes'],
    ['31', 'days'],
    ['0', 'days'],
    ['1.5', 'days'],
    ['', 'hours'],
  ] as const)('rejects %s %s', (amount, unit) => expect(custom(amount, unit)).toBeUndefined())
})

it('reads the view limit', () => {
  expect(viewLimit(draft, limits)).toBeNull()
  expect(viewLimit({ ...draft, views: 'once' }, limits)).toBe(1)
  expect(viewLimit({ ...draft, views: 'custom', viewsAmount: '100' }, limits)).toBe(100)
  expect(viewLimit({ ...draft, views: 'custom', viewsAmount: '101' }, limits)).toBeUndefined()
  expect(parseWhole('1e2', 1, 100)).toBeUndefined()
})

it('keeps at most the allowed files and reports the rest', () => {
  const nine = Array.from({ length: 9 }, () => file(1))
  const result = addFiles(nine, [file(1), file(1), file(1, 'x'.repeat(256))], 10)
  expect(result.files).toHaveLength(10)
  expect(result).toMatchObject({ skipped: 1, longNames: 1 })
})
