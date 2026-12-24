import type { ReactNode } from 'react'
import { AshMark, BrokenSeal, SealMark } from '../../components/seal-mark'
import { SHEET } from '../../components/sheet'

/**
 * The letter. Sealed: closed under its flap, the wax seal on the point. Gone: the same envelope with only ash
 * where the seal was. Broken: the flap is up, the two halves of the seal lie at the top of the page.
 */
export function Envelope({ state, children }: { state: 'sealed' | 'gone' | 'broken'; children: ReactNode }) {
  if (state === 'broken') {
    return (
      <div className={`mx-auto max-w-2xl px-5 pt-6 pb-8 sm:px-10 sm:pt-9 sm:pb-10 ${SHEET}`}>
        <BrokenSeal className="mb-4 ml-1 size-16 sm:size-20" />
        <div className="motion-safe:animate-rise motion-safe:[animation-delay:140ms]">{children}</div>
      </div>
    )
  }
  const Mark = state === 'gone' ? AshMark : SealMark
  return (
    <div className={`mx-auto max-w-xl overflow-hidden ${SHEET}`}>
      <div aria-hidden="true" className="relative h-28 sm:h-36">
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" className="absolute inset-0 size-full">
          <path d="M0 0L50 64L100 0Z" className="fill-flap" />
          <path d="M0 0L50 64L100 0" className="fill-none stroke-line" vectorEffect="non-scaling-stroke" />
        </svg>
        <Mark className="absolute top-[64%] left-1/2 size-20 -translate-x-1/2 -translate-y-1/2 sm:size-24" />
      </div>
      <div className="px-5 pt-6 pb-7 sm:px-10 sm:pt-8 sm:pb-10">{children}</div>
    </div>
  )
}
