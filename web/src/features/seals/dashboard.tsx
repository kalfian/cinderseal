import { PenLine } from 'lucide-react'
import { ButtonLink } from '../../components/button'
import { PageHeading, SectionHeading } from '../../components/heading'
import { Meter } from '../../components/meter'
import { EmptyState, ErrorNotice, LoadState } from '../../components/notice'
import { SealMark } from '../../components/seal-mark'
import { SHEET } from '../../components/sheet'
import { useI18n } from '../../i18n'
import { api } from '../../lib/api'
import type { Seal } from '../../lib/api-types'
import { useLoad, useNow } from '../../lib/hooks'
import { SealRow } from './seal-row'

export function DashboardPage() {
  const { t, size } = useI18n()
  const { data, error, reload } = useLoad(api.seals)
  const now = useNow(15_000)
  const active = data?.seals.filter((seal) => seal.status === 'active') ?? []
  const burned = data?.seals.filter((seal) => seal.status === 'burned') ?? []

  return (
    <div className="grid gap-10">
      <div className="flex flex-wrap items-end justify-between gap-x-10 gap-y-5">
        <PageHeading title={t('seals.title')} />
        {data && data.seals.length > 0 && (
          <div className="w-full sm:w-60 sm:pb-1.5">
            <Meter
              label={t('seals.quotaLabel')}
              text={t('seals.quota', { used: size(data.usedBytes), quota: size(data.quotaBytes) })}
              used={data.usedBytes}
              max={data.quotaBytes}
            />
          </div>
        )}
      </div>
      {data ? <ErrorNotice error={error} /> : <LoadState error={error} retry={reload} />}
      {data?.seals.length === 0 && (
        <EmptyState
          art={<SealMark className="size-20 sm:size-28" />}
          title={t('seals.empty.title')}
          action={
            <ButtonLink look="wax" to="/new" className="max-sm:w-full">
              <PenLine aria-hidden />
              {t('seals.empty.action')}
            </ButtonLink>
          }
        >
          {t('seals.empty.body')}
        </EmptyState>
      )}
      {data && data.seals.length > 0 && (
        <>
          <Section id="seals-active" title={t('seals.active')} seals={active} now={now} empty={t('seals.noneActive')} />
          {burned.length > 0 && (
            <Section id="seals-burned" title={t('seals.burned')} seals={burned} now={now} note={t('seals.burnedNote')} />
          )}
        </>
      )}
    </div>
  )
}

/** Active seals lie on a sheet of paper. Burned ones are only a record, so they sit on the bare desk. */
function Section({
  id,
  title,
  seals,
  now,
  note,
  empty,
}: {
  id: string
  title: string
  seals: Seal[]
  now: number
  note?: string
  empty?: string
}) {
  const burned = Boolean(note)
  return (
    <section aria-labelledby={id} className="grid gap-3">
      <SectionHeading id={id} count={seals.length}>
        {title}
      </SectionHeading>
      {note && <p className="text-sm text-muted">{note}</p>}
      {seals.length > 0 ? (
        <ul className={burned ? 'divide-y divide-line' : `${SHEET} divide-y divide-line`}>
          {seals.map((seal) => (
            <SealRow key={seal.id} seal={seal} now={now} />
          ))}
        </ul>
      ) : (
        <p className="py-3 text-muted">{empty}</p>
      )}
    </section>
  )
}
