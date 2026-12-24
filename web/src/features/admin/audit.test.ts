import { describe, expect, it } from 'vitest'
import { createTranslator } from '../../i18n'
import { auditActionText } from './audit-text'

describe('auditActionText', () => {
  // The list in docs/API.md.
  const actions =
    'setup_completed user_registered user_created password_rerolled role_changed user_disabled user_enabled user_deleted settings_changed backup_restored seal_access_changed seal_burned token_created token_revoked'
  it.each(actions.split(' '))('translates %s', (action) => {
    const id = auditActionText(action, createTranslator('id'))
    expect(id).not.toBe(auditActionText(action, createTranslator('en')))
    expect(id).not.toContain('_')
  })
  it('keeps unknown actions readable', () => {
    expect(auditActionText('quota_raised', createTranslator('id'))).toBe('Quota raised')
    expect(auditActionText('constructor', createTranslator('en'))).toBe('Constructor')
  })
})
