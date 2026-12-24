import { Globe, KeyRound } from 'lucide-react'
import { Link } from 'react-router'
import { Fuse } from '../../components/fuse'
import { useI18n } from '../../i18n'
import type { Seal } from '../../lib/api-types'
import { accessText, burnText, timeLeft, viewsText } from './facts'

export function SealRow({ seal, now }: { seal: Seal; now: number }) {
  const i18n = useI18n()
  const { t, size, dateTime } = i18n
  const burned = seal.status === 'burned'
  const AccessIcon = seal.access === 'public' ? Globe : KeyRound
  return (
    <li className="group relative grid gap-x-8 gap-y-2 border-t border-line py-4 first:border-t-0 sm:grid-cols-[minmax(0,1fr)_15rem] sm:items-center">
      <div className="min-w-0">
        <h3 className="truncate text-base">
          <Link
            to={`/seals/${seal.id}`}
            className={`underline-offset-4 outline-offset-4 group-hover:underline after:absolute after:inset-0 ${burned ? 'text-muted' : ''}`}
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
      <div className="grid gap-1">
        <Fuse createdAt={seal.createdAt} expiresAt={seal.expiresAt} now={now} burned={burned} />
        <p className="flex flex-wrap justify-between gap-x-3 text-sm text-muted">
          {burned ? (
            <>
              <span>{burnText(seal, i18n)}</span>
              {seal.burnedAt && <time dateTime={seal.burnedAt}>{dateTime(seal.burnedAt)}</time>}
            </>
          ) : (
            <span className="tabular-nums">{timeLeft(seal, now, i18n)}</span>
          )}
        </p>
      </div>
    </li>
  )
}
