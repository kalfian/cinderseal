import type { ComponentProps } from 'react'

/** Paper lying on the desk. The one raised surface: sheets are never nested. */
export const SHEET = 'rounded-sheet bg-paper shadow-sheet'

export function Sheet({ className = '', ...props }: ComponentProps<'div'>) {
  return <div {...props} className={`${SHEET} ${className}`} />
}
