import type { MessageKey, Translator } from '../i18n'
import { messages } from '../i18n'
import { ApiError } from './api'

/** What the server rejects by field, in the words of the form. */
const FIELD_MESSAGES = {
  username: 'invalid.username',
  password: 'invalid.password',
  newPassword: 'invalid.samePassword',
  label: 'invalid.label',
  name: 'invalid.tokenName',
  scopes: 'invalid.scopes',
} as const satisfies Record<string, MessageKey>

/** Translates a failure by its code. Never shows raw error text, which could hold request details. */
export function errorText(error: unknown, { t, duration }: Translator): string {
  if (!(error instanceof ApiError)) return t('error.unknown')
  const { code, fields } = error
  if (code === 'rate_limited' && fields.retryAfter) {
    return t('error.rate_limited_for', { time: duration(fields.retryAfter) })
  }
  if (code === 'validation' && fields.field && Object.hasOwn(FIELD_MESSAGES, fields.field)) {
    return t(FIELD_MESSAGES[fields.field as keyof typeof FIELD_MESSAGES])
  }
  const key = `error.${code}`
  return Object.hasOwn(messages.en, key) && key !== 'error.rate_limited_for'
    ? t(key as 'error.unknown')
    : t('error.unknown')
}

export const hasCode = (error: unknown, code: string): error is ApiError =>
  error instanceof ApiError && error.code === code

/** The session is missing, or its owner first has to replace a temporary password. */
export const needsLogin = (error: unknown) =>
  ['login_required', 'unauthorized', 'password_change_required'].some((code) => hasCode(error, code))
