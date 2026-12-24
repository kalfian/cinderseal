/**
 * The time a seal has left, drawn as a fuse: the unburnt cord on the left, a glowing tip, ash on the right.
 * Decorative, because the same time is always written next to it.
 */
export function Fuse({ createdAt, expiresAt, now, burned }: { createdAt: string; expiresAt: string; now: number; burned?: boolean }) {
  const start = Date.parse(createdAt)
  const share = (Date.parse(expiresAt) - now) / (Date.parse(expiresAt) - start)
  const tip = `${burned ? 0 : Math.min(98, Math.max(2, share * 100)).toFixed(1)}%`
  return (
    <svg aria-hidden="true" className="block h-3 w-full overflow-visible">
      <line x1={tip} x2="100%" y1="6" y2="6" className="stroke-edge" strokeWidth="2" strokeDasharray="0.1 5" strokeLinecap="round" />
      {!burned && (
        <>
          <line x1="0" x2={tip} y1="6" y2="6" className="stroke-ink" strokeWidth="3" strokeLinecap="round" />
          <circle cx={tip} cy="6" r="6" className="fill-ember/30" />
          <circle cx={tip} cy="6" r="3.5" className="fill-ember" />
        </>
      )}
    </svg>
  )
}
