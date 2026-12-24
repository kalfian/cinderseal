import { describe, expect, it } from 'vitest'
import { createTranslator, messages, type Messages } from './index'

const placeholders = (text: string) => [...text.matchAll(/\{\w+\}/g)].map(String).sort()

describe('messages', () => {
  it('has every message in both languages, with the same placeholders', () => {
    expect(Object.keys(messages.id).sort()).toEqual(Object.keys(messages.en).sort())
    for (const key of Object.keys(messages.en) as (keyof Messages)[]) {
      expect(messages.id[key].trim(), key).not.toBe('')
      expect(placeholders(messages.id[key]), key).toEqual(placeholders(messages.en[key]))
    }
  })

  it('fails the typecheck for missing keys and variables', () => {
    const { t } = createTranslator('en')
    // @ts-expect-error a language without all keys
    const incomplete: Messages = { 'app.retry': 'x' }
    // @ts-expect-error an unknown key
    const unknown = () => t('no.such.key')
    // @ts-expect-error a missing variable
    const missing = () => t('seal.timeLeft')
    expect([incomplete, unknown, missing]).toHaveLength(3)
  })

  it('fills variables and picks plural forms', () => {
    const en = createTranslator('en')
    expect(en.t('seals.quota', { used: '1 MB', quota: '2 MB' })).toBe('1 MB of 2 MB used')
    expect(en.plural('seal.views', 1)).toBe('1 view')
    expect(en.plural('seal.views', 0)).toBe('0 views')
    expect(en.plural('result.burnsViews', 1, { time: '1 day' })).toContain('1 day or 1 view,')
    expect(createTranslator('id').plural('seal.views', 1)).toBe('Dibuka 1 kali')
  })
})
