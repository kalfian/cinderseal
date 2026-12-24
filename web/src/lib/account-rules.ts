import type { Translator } from '../i18n'

const USERNAME = /^[a-z0-9][a-z0-9._-]{2,31}$/
export const MIN_PASSWORD = 8
const MAX_PASSWORD = 256

/** Counts characters the way the crypto module does: an emoji is one. */
export const passwordLength = (password: string) => [...password.normalize('NFC')].length

export const normalizeUsername = (username: string) => username.trim().toLowerCase()

export function usernameError(username: string, t: Translator['t']): string | undefined {
  return USERNAME.test(normalizeUsername(username)) ? undefined : t('invalid.username')
}

export function passwordError(password: string, t: Translator['t']): string | undefined {
  const length = passwordLength(password)
  if (length < MIN_PASSWORD) return t('invalid.password')
  return length > MAX_PASSWORD ? t('invalid.passwordLong') : undefined
}

/** Drops fields without a message; undefined when nothing is wrong. */
export function onlyErrors<K extends string>(errors: Record<K, string | undefined>): Partial<Record<K, string>> | undefined {
  const found = Object.entries(errors).filter(([, message]) => message)
  return found.length > 0 ? (Object.fromEntries(found) as Partial<Record<K, string>>) : undefined
}
