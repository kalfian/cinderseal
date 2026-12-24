import { Plus } from 'lucide-react'
import type { ReactNode } from 'react'
import { ButtonLink } from '../../components/button'
import { PageHeading } from '../../components/heading'
import { Meter } from '../../components/meter'
import { ErrorNotice, LoadState } from '../../components/notice'
import { SealMark } from '../../components/seal-mark'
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
      <div className="flex flex-wrap items-end justify-between gap-x-8 gap-y-5">
        <PageHeading title={t('seals.title')} />
        {data && data.seals.length > 0 && (
          <ButtonLink look="wax" to="/new" className="max-sm:w-full">
            <Plus aria-hidden />
            {t('seals.new')}
          </ButtonLink>
        )}
      </div>
      {data ? <ErrorNotice error={error} /> : <LoadState error={error} retry={reload} />}
      {data?.seals.length === 0 && <EmptyState />}
      {data && data.seals.length > 0 && (
        <>
          <Section title={t('seals.active')} seals={active} now={now} empty={t('seals.noneActive')} />
          {burned.length > 0 && (
            <Section title={t('seals.burned')} seals={burned} now={now} note={t('seals.burnedNote')} />
          )}
          <div className="max-w-xs">
            <Meter
              label={t('seals.quotaLabel')}
              text={t('seals.quota', { used: size(data.usedBytes), quota: size(data.quotaBytes) })}
              used={data.usedBytes}
              max={data.quotaBytes}
            />
          </div>
        </>
      )}
    </div>
  )
}

function Section({ title, seals, now, note, empty }: { title: string; seals: Seal[]; now: number; note?: string; empty?: string }) {
  return (
    <section className="grid gap-2">
      <SectionTitle count={seals.length}>{title}</SectionTitle>
      {note && <p className="text-sm text-muted">{note}</p>}
      {seals.length > 0 ? (
        <ul>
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

function SectionTitle({ count, children }: { count: number; children: ReactNode }) {
  return (
    <h2 className="flex items-baseline gap-2 border-b-2 border-ink pb-2 text-lg">
      {children} <span className="font-sans text-base text-muted tabular-nums">{count}</span>
    </h2>
  )
}

function EmptyState() {
  const { t } = useI18n()
  return (
    <section className="grid justify-items-start gap-5 rounded-base bg-paper p-6 shadow-sheet sm:grid-cols-[auto_1fr] sm:gap-x-10 sm:p-10">
      <SealMark className="size-20 sm:row-span-2 sm:size-32" />
      <div className="grid gap-2 self-end">
        <h2 className="text-lg">{t('seals.empty.title')}</h2>
        <p className="max-w-[50ch] text-muted">{t('seals.empty.body')}</p>
      </div>
      <ButtonLink look="wax" to="/new">
        {t('seals.empty.action')}
      </ButtonLink>
    </section>
  )
}
