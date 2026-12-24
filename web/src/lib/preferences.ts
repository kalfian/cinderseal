import type { Locale } from './format'

export type Theme = 'system' | 'light' | 'dark'

/** public/theme.js reads the same keys before first paint. */
const THEME_KEY = 'cinderseal.theme'
const LOCALE_KEY = 'cinderseal.locale'

function read(key: string): string | null {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function write(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
  } catch {
    // Storage is blocked: the choice lasts until the page is closed.
  }
}

export function savedTheme(): Theme {
  const theme = read(THEME_KEY)
  return theme === 'light' || theme === 'dark' ? theme : 'system'
}

export function applyTheme(theme: Theme) {
  if (theme === 'system') delete document.documentElement.dataset.theme
  else document.documentElement.dataset.theme = theme
  write(THEME_KEY, theme)
}

export function savedLocale(): Locale {
  return read(LOCALE_KEY) === 'id' ? 'id' : 'en'
}

export function applyLocale(locale: Locale) {
  document.documentElement.lang = locale
  write(LOCALE_KEY, locale)
}
