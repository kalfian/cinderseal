import type { Limits } from './api-types'

export const MIN_EXPIRY_SECONDS = 300
export const MAX_LABEL = 100
export const MAX_FILE_NAME = 255

/** Whole numbers only: "1e2", "1.5" and an empty field are not one. */
export function parseWhole(value: string, min: number, max: number): number | undefined {
  if (!/^\d+$/.test(value.trim())) return undefined
  const number = Number(value)
  return number >= min && number <= max ? number : undefined
}

export const UNIT_SECONDS = { minutes: 60, hours: 3600, days: 86400 } as const
export type ExpiryUnit = keyof typeof UNIT_SECONDS

export function contentBytes(text: string, files: readonly File[]): number {
  return new TextEncoder().encode(text).length + files.reduce((sum, file) => sum + file.size, 0)
}

export function addFiles(current: readonly File[], added: readonly File[], maxFiles: number) {
  const named = added.filter((file) => file.name.length <= MAX_FILE_NAME)
  const files = [...current, ...named].slice(0, maxFiles)
  return {
    files,
    skipped: current.length + named.length - files.length,
    longNames: added.length - named.length,
  }
}

export interface Draft {
  text: string
  files: File[]
  label: string
  /** Seconds as text for a preset, or 'custom'. */
  expiry: string
  expiryAmount: string
  expiryUnit: ExpiryUnit
  views: 'none' | 'once' | 'custom'
  viewsAmount: string
}

export function expirySeconds(draft: Draft, limits: Limits): number | undefined {
  if (draft.expiry !== 'custom') return Number(draft.expiry)
  const amount = parseWhole(draft.expiryAmount, 1, limits.maxExpirySeconds)
  const seconds = amount && amount * UNIT_SECONDS[draft.expiryUnit]
  return seconds && seconds >= MIN_EXPIRY_SECONDS && seconds <= limits.maxExpirySeconds ? seconds : undefined
}

/** null means no limit, undefined means the entry is not valid. */
export function viewLimit(draft: Draft, limits: Limits): number | null | undefined {
  if (draft.views === 'none') return null
  return draft.views === 'once' ? 1 : parseWhole(draft.viewsAmount, 1, limits.maxViews)
}

export type DraftProblem = 'empty' | 'tooBig' | 'label' | 'expiry' | 'views'

export function draftProblems(draft: Draft, limits: Limits): Set<DraftProblem> {
  const problems = new Set<DraftProblem>()
  const bytes = contentBytes(draft.text, draft.files)
  if (draft.text.trim() === '' && draft.files.length === 0) problems.add('empty')
  if (bytes > limits.maxSealBytes) problems.add('tooBig')
  if ([...draft.label.trim()].length > MAX_LABEL) problems.add('label')
  if (expirySeconds(draft, limits) === undefined) problems.add('expiry')
  if (viewLimit(draft, limits) === undefined) problems.add('views')
  return problems
}
