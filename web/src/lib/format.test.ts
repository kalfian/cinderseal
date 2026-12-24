import { describe, expect, it } from 'vitest'
import { formatCountdown, formatDuration, formatSize, safeFileName, toLocalInput } from './format'

describe('formatSize', () => {
  it.each([
    [0, '0 bytes'],
    [1023, '1,023 bytes'],
    [1536, '1.5 KB'],
    [20 * 1024 ** 2, '20 MB'],
    [10 * 1024 ** 3, '10 GB'],
  ])('%i', (bytes, text) => expect(formatSize(bytes, 'en')).toBe(text))
  it('uses a decimal comma in Indonesian', () => expect(formatSize(1536, 'id')).toBe('1,5 KB'))
})

describe('formatDuration', () => {
  it.each([
    [2592000, '30 days'],
    [86400 + 3 * 3600 + 59, '1 day, 3 hours'],
    [3599, '59 minutes, 59 seconds'],
    [3605, '1 hour'],
    [0, '0 seconds'],
    [-5, '0 seconds'],
  ])('%i', (seconds, text) => expect(formatDuration(seconds, 'en')).toBe(text))
  it('speaks Indonesian', () => expect(formatDuration(7200, 'id')).toBe('2 jam'))
})

it('counts down without showing zero early', () => {
  expect(formatCountdown(899.2)).toBe('15:00')
  expect(formatCountdown(5)).toBe('0:05')
  expect(formatCountdown(-1)).toBe('0:00')
})

it('removes characters that disguise a file name', () => {
  expect(safeFileName('invoice\u202Efdp.exe')).toBe('invoicefdp.exe')
  expect(safeFileName('\u200B')).toBe('file')
  expect(safeFileName('laporan 1.pdf')).toBe('laporan 1.pdf')
})

it('round-trips a time through a datetime-local input', () => {
  const iso = '2026-12-24T10:30:00.000Z'
  expect(new Date(toLocalInput(iso)).toISOString()).toBe(iso)
})
