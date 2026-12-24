export type Locale = 'en' | 'id'

export const MIB = 1024 ** 2
export const GIB = 1024 ** 3
const SIZE_UNITS = ['byte', 'KB', 'MB', 'GB', 'TB']

/** Binary multiples with the everyday unit names, as file managers show them. */
export function formatSize(bytes: number, locale: Locale): string {
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < SIZE_UNITS.length - 1) {
    value /= 1024
    unit++
  }
  if (unit === 0) return formatUnit(value, 'byte', locale)
  const digits = value >= 100 ? 0 : 1
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: digits }).format(value)} ${SIZE_UNITS[unit]}`
}

const DURATION_UNITS = [
  ['day', 86400],
  ['hour', 3600],
  ['minute', 60],
  ['second', 1],
] as const

/** The largest one or two units, for example "2 days, 4 hours". Rounds down, so it never promises extra time. */
export function formatDuration(seconds: number, locale: Locale): string {
  let rest = Math.max(0, Math.floor(seconds))
  const first = DURATION_UNITS.findIndex(([, size]) => rest >= size)
  if (first === -1) return formatUnit(0, 'second', locale)
  const parts: string[] = []
  for (const [unit, size] of DURATION_UNITS.slice(first, first + 2)) {
    const count = Math.floor(rest / size)
    rest -= count * size
    if (count > 0) parts.push(formatUnit(count, unit, locale))
  }
  return parts.join(', ')
}

function formatUnit(value: number, unit: string, locale: Locale) {
  return new Intl.NumberFormat(locale, { style: 'unit', unit, unitDisplay: 'long' }).format(value)
}

/** "14:59" for a lock countdown. */
export function formatCountdown(seconds: number): string {
  const rest = Math.max(0, Math.ceil(seconds))
  return `${Math.floor(rest / 60)}:${String(rest % 60).padStart(2, '0')}`
}

export function formatDateTime(iso: string, locale: Locale): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso))
}

/** Control and direction characters could disguise a file name ("invoice\u202Efdp.exe"). */
export function safeFileName(name: string): string {
  return name.replace(/[\p{Cc}\p{Cf}]/gu, '') || 'file'
}

/** Value for a datetime-local input, in the viewer's time zone. */
export function toLocalInput(iso: string): string {
  const date = new Date(iso)
  return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16)
}
