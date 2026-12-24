import { useId } from 'react'

const WAX =
  'M32.0 4.0C35.0 3.5 38.6 2.3 41.4 3.1C44.2 3.8 46.9 6.4 49.0 8.5C51.2 10.7 52.6 13.4 54.3 15.8C56.1 18.2 58.1 20.3 59.6 23.0C61.0 25.7 63.0 29.0 63.0 32.0C63.0 35.0 60.9 38.2 59.4 40.9C57.9 43.6 55.9 45.7 54.2 48.1C52.4 50.5 50.9 52.8 48.8 55.1C46.7 57.4 44.5 60.7 41.7 61.9C38.9 63.0 35.0 62.6 32.0 62.0C29.0 61.4 26.4 59.3 23.5 58.2C20.6 57.2 17.4 57.2 14.7 55.8C12.0 54.4 9.0 52.4 7.4 49.9C5.8 47.4 5.6 43.7 5.2 40.7C4.7 37.7 4.8 34.9 4.8 32.0C4.8 29.1 4.6 26.2 5.0 23.2C5.4 20.2 5.4 16.4 7.1 13.9C8.7 11.4 12.1 9.7 14.8 8.4C17.6 7.1 20.7 6.7 23.5 5.9C26.4 5.2 29.0 4.5 32.0 4.0Z'
const FLAME = 'M33 12.5C34 21 45 25.5 45 37.5A13 13 0 0 1 19 37.5C19 31 23.4 28.6 24 22.6C27.2 24.6 28.6 27 28.8 29.6C32 25.4 33.6 19.6 33 12.5Z'
const KEYHOLE = 'M32 33.6a3.9 3.9 0 0 0-2.1 7.2L28.8 46h6.4l-1.1-5.2A3.9 3.9 0 0 0 32 33.6Z'

function Stamp() {
  return (
    <>
      <path className="fill-wax" d={WAX} />
      <circle className="fill-none stroke-wax-deep" cx="32" cy="32" r="23" strokeWidth="1.5" />
      <path className="fill-flame" d={FLAME} />
      <path className="fill-wax-deep" d={KEYHOLE} />
    </>
  )
}

export function SealMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 64 64" aria-hidden="true" className={className}>
      <Stamp />
    </svg>
  )
}

/**
 * The seal at the moment it is pressed: it comes down, and the wax spreads once. Without motion it is simply
 * there. Decorative.
 */
export function StampedSeal({ className = '' }: { className?: string }) {
  return (
    <span aria-hidden="true" className={`relative grid shrink-0 place-items-center ${className}`}>
      <span className="stamp-ring absolute inset-0 rounded-full border-2 border-wax" />
      <SealMark className="size-full motion-safe:animate-stamp" />
    </span>
  )
}

/**
 * The seal in two halves. It snaps apart once on mount and stays that way; under reduced motion it is shown
 * already broken. Decorative.
 */
export function BrokenSeal({ className }: { className?: string }) {
  const id = useId()
  return (
    <svg viewBox="0 0 64 64" aria-hidden="true" className={`overflow-visible ${className ?? ''}`}>
      <clipPath id={`${id}-l`}>
        <path d="M0 0H34L29 13L36 23L28 34L35 44L30 53L33 64H0Z" />
      </clipPath>
      <clipPath id={`${id}-r`}>
        <path d="M64 0H34L29 13L36 23L28 34L35 44L30 53L33 64H64Z" />
      </clipPath>
      <g className="seal-half-left">
        <g clipPath={`url(#${id}-l)`}>
          <Stamp />
        </g>
      </g>
      <g className="seal-half-right">
        <g clipPath={`url(#${id}-r)`}>
          <Stamp />
        </g>
      </g>
    </svg>
  )
}

/** Where a seal was: a ring of ash. For seals that have burned or cannot be found. Decorative. */
export function AshMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 64 64" aria-hidden="true" className={className}>
      <path className="fill-flap stroke-edge" strokeWidth="1.5" strokeDasharray="2 4" strokeLinecap="round" d={WAX} />
      <path className="fill-none stroke-edge" strokeWidth="1.5" strokeLinejoin="round" d={FLAME} />
    </svg>
  )
}
