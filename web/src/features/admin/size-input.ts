import { GIB, MIB } from '../../lib/format'

export interface SizeInput {
  amount: string
  unit: 'MB' | 'GB'
}

const UNITS = { MB: MIB, GB: GIB }

export function splitSize(bytes: number): SizeInput {
  const unit = bytes >= GIB && bytes % (GIB / 4) === 0 ? 'GB' : 'MB'
  return { amount: String(Number((bytes / UNITS[unit]).toFixed(2))), unit }
}

/** Accepts a decimal comma, as Indonesian writes it. */
export function parseSize({ amount, unit }: SizeInput, min: number, max: number): number | undefined {
  const text = amount.trim().replace(',', '.')
  if (!/^\d+(\.\d+)?$/.test(text)) return undefined
  const bytes = Math.round(Number(text) * UNITS[unit])
  return bytes >= min && bytes <= max ? bytes : undefined
}
