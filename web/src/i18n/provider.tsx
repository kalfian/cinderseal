import { useMemo, useState, type ReactNode } from 'react'
import type { Locale } from '../lib/format'
import { applyLocale, savedLocale } from '../lib/preferences'
import { createTranslator, I18nContext } from './index'

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocale] = useState<Locale>(savedLocale)
  const value = useMemo(
    () => ({
      ...createTranslator(locale),
      setLocale: (next: Locale) => {
        applyLocale(next)
        setLocale(next)
      },
    }),
    [locale],
  )
  return <I18nContext value={value}>{children}</I18nContext>
}
