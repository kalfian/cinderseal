import type { ReactNode } from 'react'

export function Tag({ strong = false, children }: { strong?: boolean; children: ReactNode }) {
  return (
    <span
      className={`inline-flex items-center rounded-full px-2.5 py-0.5 font-sans text-xs font-semibold ${strong ? 'bg-wash text-wax-text' : 'bg-flap text-muted shadow-[inset_0_0_0_1px_var(--line)]'}`}
    >
      {children}
    </span>
  )
}
