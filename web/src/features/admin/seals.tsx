import { Flame } from 'lucide-react'
import { useCallback, useState } from 'react'
import { Button } from '../../components/button'
import { Choices } from '../../components/choices'
import { ConfirmDialog } from '../../components/dialog'
import { PageHeading } from '../../components/heading'
import { PagedList } from '../../components/load-more'
import { Meter } from '../../components/meter'
import { ErrorNotice, LoadState } from '../../components/notice'
import { useI18n } from '../../i18n'
import { api, type AdminSealPage } from '../../lib/api'
import type { AdminSeal, SealFacts } from '../../lib/api-types'
import { useAction, useNow, usePages } from '../../lib/hooks'
import { accessText, burnText, timeLeft, viewsText } from '../seals/facts'

type Status = SealFacts['status']

export function AdminSealsPage() {
  const { t } = useI18n()
  const [status, setStatus] = useState<Status>('active')
  const [burns, setBurns] = useState(0)
  return (
    <div className="grid gap-6">
      {/* A burned seal leaves the list with its focused button: the new key gives the focus back to the heading. */}
      <PageHeading key={burns} title={t('admin.seals')}>
        {t('adminSeals.intro')}
      </PageHeading>
      <Choices
        legend={t('adminSeals.status')}
        value={status}
        onChange={setStatus}
        options={[
          { value: 'active', label: t('seals.active') },
          { value: 'burned', label: t('seals.burned') },
        ]}
      />
      <SealList key={status} status={status} onBurned={() => setBurns((n) => n + 1)} />
    </div>
  )
}

const append = (shown: AdminSealPage, page: AdminSealPage) => ({ ...page, seals: [...shown.seals, ...page.seals] })

function SealList({ status, onBurned }: { status: Status; onBurned: () => void }) {
  const { t, size } = useI18n()
  const load = useCallback((before?: string) => api.admin.seals(status, before), [status])
  const list = usePages(load, append)
  const { data, error, reload, update } = list
  const action = useAction()
  const now = useNow(15_000)
  const [asking, setAsking] = useState<{ seal: AdminSeal; about: 'burn' | 'public' }>()

  // Changes are applied to the rows on screen, so the pages loaded so far stay.
  async function setAccess(id: string, access: AdminSeal['access']) {
    const { seal } = await api.admin.setSealAccess(id, access)
    update((shown) => ({ ...shown, seals: shown.seals.map((item) => (item.id === id ? seal : item)) }))
  }

  async function burn({ id, sizeBytes }: AdminSeal) {
    await api.admin.burnSeal(id)
    update((shown) => ({
      ...shown,
      usedBytes: Math.max(0, shown.usedBytes - sizeBytes),
      seals: shown.seals.filter((item) => item.id !== id),
    }))
    onBurned()
  }

  if (!data) return <LoadState error={error} retry={reload} />
  return (
    <>
      <ErrorNotice error={action.error} />
      <div className="max-w-xs">
        <Meter
          label={t('adminSeals.quota')}
          text={t('seals.quota', { used: size(data.usedBytes), quota: size(data.quotaBytes) })}
          used={data.usedBytes}
          max={data.quotaBytes}
        />
      </div>
      {data.seals.length === 0 && !list.hasMore && (
        <p className="text-muted">{t(status === 'active' ? 'adminSeals.empty' : 'adminSeals.emptyBurned')}</p>
      )}
      <PagedList list={list} count={data.seals.length}>
        {data.seals.map((seal) => (
          <AdminSealRow
            key={seal.id}
            seal={seal}
            now={now}
            busy={action.busy}
            onBurn={() => setAsking({ seal, about: 'burn' })}
            // Opening up asks first; restricting is safe and happens at once.
            onAccess={() => {
              if (seal.access === 'login') setAsking({ seal, about: 'public' })
              else void action.run(() => setAccess(seal.id, 'login'))
            }}
          />
        ))}
      </PagedList>
      {asking && (
        <ConfirmDialog
          title={
            asking.about === 'burn'
              ? t('adminSeals.burn.title', { owner: asking.seal.owner })
              : t('adminSeals.public.title')
          }
          body={
            asking.about === 'burn' ? t('detail.burn.body') : t('adminSeals.public.body', { owner: asking.seal.owner })
          }
          confirm={asking.about === 'burn' ? t('detail.burn.confirm') : t('adminSeals.makePublic')}
          look={asking.about === 'burn' ? 'ember' : 'wax'}
          onConfirm={async () => {
            await (asking.about === 'burn' ? burn(asking.seal) : setAccess(asking.seal.id, 'public'))
            setAsking(undefined)
          }}
          onClose={() => setAsking(undefined)}
        />
      )}
    </>
  )
}

function AdminSealRow({
  seal,
  now,
  busy,
  onBurn,
  onAccess,
}: {
  seal: AdminSeal
  now: number
  busy: boolean
  onBurn: () => void
  onAccess: () => void
}) {
  const i18n = useI18n()
  const { t, size, dateTime } = i18n
  const burned = seal.status === 'burned'
  const shortId = seal.id.slice(0, 8)
  const accessAction = t(seal.access === 'login' ? 'adminSeals.makePublic' : 'adminSeals.makeLogin')
  return (
    <li className="flex flex-wrap items-center gap-x-6 gap-y-3 border-t border-line py-4">
      <div className="min-w-0 flex-1 basis-72">
        <h2 className="flex flex-wrap items-baseline gap-x-3 text-base">
          <span className="break-all">{seal.owner}</span>
          <span className="font-mono text-sm font-normal text-muted">{t('adminSeals.id', { id: shortId })}</span>
        </h2>
        <p className="flex flex-wrap gap-x-4 text-sm text-muted tabular-nums">
          <span className={burned ? '' : 'font-semibold text-ink'}>
            {burned ? burnText(seal, i18n, 'admin') : timeLeft(seal, now, i18n)}
          </span>
          <span>{accessText(seal, i18n)}</span>
          <span>{viewsText(seal, i18n)}</span>
          <span>{size(seal.sizeBytes)}</span>
          <span>{dateTime(seal.createdAt)}</span>
        </p>
      </div>
      {!burned && (
        <div className="flex flex-wrap gap-2">
          <Button
            disabled={busy}
            onClick={onAccess}
            aria-label={t('adminSeals.accessFor', { action: accessAction, id: shortId })}
          >
            {accessAction}
          </Button>
          <Button disabled={busy} onClick={onBurn} aria-label={t('adminSeals.burnFor', { id: shortId })}>
            <Flame aria-hidden className="text-ember" />
            {t('adminSeals.burn')}
          </Button>
        </div>
      )}
    </li>
  )
}
