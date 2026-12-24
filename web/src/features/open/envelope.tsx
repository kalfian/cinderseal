import type { ReactNode } from 'react'
import { BreakingSeal, SealMark } from '../../components/seal-mark'

/** The letter: closed under its seal, or opened with the seal falling away once. */
export function Envelope({ state, children }: { state: 'sealed' | 'broken'; children: ReactNode }) {
  const broken = state === 'broken'
  return (
    <div className="mx-auto max-w-2xl rounded-base bg-paper shadow-sheet">
      <div aria-hidden="true" className={`relative overflow-hidden rounded-t-base ${broken ? 'h-16 border-b border-line bg-flap' : 'h-32 sm:h-36'}`}>
        {!broken && (
          <>
            <svg viewBox="0 0 100 100" preserveAspectRatio="none" className="absolute inset-0 size-full">
              <path d="M0 0L50 62L100 0Z" className="fill-flap stroke-line" vectorEffect="non-scaling-stroke" />
            </svg>
            <SealMark className="absolute top-[62%] left-1/2 size-24 -translate-x-1/2 -translate-y-1/2" />
          </>
        )}
      </div>
      <div className="relative px-5 pt-4 pb-8 sm:px-10 sm:pb-10">
        {broken && <BreakingSeal className="pointer-events-none absolute -top-8 left-1/2 z-10 size-24 -translate-x-1/2" />}
        {children}
      </div>
    </div>
  )
}
