import { describe, expect, it } from 'vitest'
import type { SealInfo } from '../../lib/api-types'
import { openReducer, type OpenState } from './machine'

const now = Date.parse('2026-12-24T10:00:00Z')
const info: SealInfo = {
  access: 'public',
  loginRequired: false,
  cryptoVersion: 1,
  salt: 'SALT',
  sizeBytes: 10,
  expiresAt: '2026-12-25T10:00:00Z',
  viewsRemaining: 1,
  lockedUntil: null,
}
const loading: OpenState = { step: 'loading' }

describe('openReducer', () => {
  it('asks for the password once the seal is known', () => {
    expect(openReducer(loading, { type: 'info', info, now })).toMatchObject({ step: 'sealed', info })
  })
  it('refuses an unknown crypto version before anything else', () => {
    const newer = { ...info, cryptoVersion: 2, loginRequired: true }
    expect(openReducer(loading, { type: 'info', info: newer, now })).toEqual({ step: 'unsupported' })
  })
  it('is locked only while the lock lasts', () => {
    const until = (lockedUntil: string) => openReducer(loading, { type: 'info', info: { ...info, lockedUntil }, now }).step
    expect(until('2026-12-24T10:15:00Z')).toBe('locked')
    expect(until('2026-12-24T09:59:59Z')).toBe('sealed')
  })
  it('takes progress only while working', () => {
    const working = openReducer(loading, { type: 'phase', phase: 'download' })
    expect(openReducer(working, { type: 'progress', progress: 0.5 })).toMatchObject({ phase: 'download', progress: 0.5 })
    expect(openReducer(loading, { type: 'progress', progress: 0.5 })).toBe(loading)
  })
})
