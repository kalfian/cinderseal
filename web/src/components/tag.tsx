import type { ReactNode } from 'react'

export function Tag({ strong = false, children }: { strong?: boolean; children: ReactNode }) {
  return (
    <span
      className={`rounded-base px-2 py-0.5 font-sans text-sm font-semibold ${strong ? 'bg-wash text-wax-text' : 'border border-line text-muted'}`}
    >
      {children}
    </span>
  )
}
