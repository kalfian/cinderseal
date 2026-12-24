import { createContext, useContext } from 'react'
import { formatDateTime, formatDuration, formatSize, type Locale } from '../lib/format'
import { en } from './en'
import { id } from './id'

export type MessageKey = keyof typeof en
export type Messages = Record<MessageKey, string>

type Placeholder<S extends string> = S extends `${string}{${infer Name}}${infer Rest}`
  ? Name | Placeholder<Rest>
  : never
type Vars<K extends MessageKey> = Record<Placeholder<(typeof en)[K]>, string | number>
type VarsArgs<K extends MessageKey> = [Placeholder<(typeof en)[K]>] extends [never] ? [] : [vars: Vars<K>]

type PluralKey = MessageKey extends infer K ? (K extends `${infer Base}.one` ? Base : never) : never
type PluralVars<K extends PluralKey> = Omit<Vars<`${K}.other`>, 'count'>
type PluralArgs<K extends PluralKey> = [keyof PluralVars<K>] extends [never] ? [] : [vars: PluralVars<K>]

export const messages: Record<Locale, Messages> = { en, id }

function fill(message: string, vars: Record<string, string | number> = {}) {
  return message.replace(/\{(\w+)\}/g, (match, name: string) => String(vars[name] ?? match))
}

export function createTranslator(locale: Locale) {
  return {
    locale,
    t: <K extends MessageKey>(key: K, ...[vars]: VarsArgs<K>) => fill(messages[locale][key], vars),
    /** Picks the `.one` or `.other` message; `{count}` is filled in. */
    plural: <K extends PluralKey>(key: K, count: number, ...[vars]: PluralArgs<K>) => {
      const form = new Intl.PluralRules(locale).select(count) === 'one' ? 'one' : 'other'
      return fill(messages[locale][`${key}.${form}`], { count, ...vars })
    },
    size: (bytes: number) => formatSize(bytes, locale),
    duration: (seconds: number) => formatDuration(seconds, locale),
    dateTime: (iso: string) => formatDateTime(iso, locale),
  }
}

export type Translator = ReturnType<typeof createTranslator>

export const I18nContext = createContext<Translator & { setLocale: (locale: Locale) => void }>({
  ...createTranslator('en'),
  setLocale: () => {},
})

export const useI18n = () => useContext(I18nContext)
