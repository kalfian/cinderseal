import { ChevronRight, Globe, KeyRound } from 'lucide-react'
import { Link } from 'react-router'
import { Fuse } from '../../components/fuse'
import { AshMark, SealMark } from '../../components/seal-mark'
import { useI18n } from '../../i18n'
import type { Seal } from '../../lib/api-types'
import { accessText, burnText, secondsLeft, timeLeft, viewsText } from './facts'

/** Under an hour, the time left is written in ember. */
const SOON = 3600

export function SealRow({ seal, now }: { seal: Seal; now: number }) {
  const i18n = useI18n()
  const { t, size, dateTime } = i18n
  const burned = seal.status === 'burned'
  const AccessIcon = seal.access === 'public' ? Globe : KeyRound
  const soon = !burned && secondsLeft(seal.expiresAt, now) < SOON
  return (
    <li
      className={
        'group relative grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-4 gap-y-3 py-4 transition-colors duration-100 ' +
        'sm:grid-cols-[auto_minmax(0,1fr)_15rem_auto] ' +
        'px-4 sm:px-6 ' +
        (burned ? '' : 'first:rounded-t-sheet last:rounded-b-sheet hover:bg-flap')
      }
    >
      {burned ? <AshMark className="size-9" /> : <SealMark className="size-9" />}
      <div className="min-w-0">
        <h3 className="truncate text-base">
          <Link
            to={`/seals/${seal.id}`}
            className={`rounded-base underline-offset-4 outline-offset-4 group-hover:underline after:absolute after:inset-0 ${burned ? 'font-semibold text-muted' : ''}`}
          >
            {seal.label || t('seal.unlabelled')}
          </Link>
        </h3>
        <p className="flex flex-wrap gap-x-4 gap-y-0.5 text-sm text-muted">
          <span className="inline-flex items-center gap-1.5">
            <AccessIcon aria-hidden className="size-4 shrink-0" />
            {accessText(seal, i18n)}
          </span>
          <span className="tabular-nums">{viewsText(seal, i18n)}</span>
          <span className="tabular-nums">{size(seal.sizeBytes)}</span>
        </p>
      </div>
      {burned ? (
        <p className="col-start-2 grid text-sm text-muted sm:col-start-3">
          <span className="font-semibold">{burnText(seal, i18n)}</span>
          {seal.burnedAt && (
            <time dateTime={seal.burnedAt} className="tabular-nums">
              {dateTime(seal.burnedAt)}
            </time>
          )}
        </p>
      ) : (
        <div className="col-start-2 grid gap-1.5 sm:col-start-3">
          <p className={`text-sm font-semibold tabular-nums ${soon ? 'text-ember-text' : ''}`}>{timeLeft(seal, now, i18n)}</p>
          <Fuse createdAt={seal.createdAt} expiresAt={seal.expiresAt} now={now} />
        </div>
      )}
      <ChevronRight aria-hidden className="size-5 text-muted max-sm:hidden" />
    </li>
  )
}
