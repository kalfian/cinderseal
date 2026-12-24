import { Flame, Globe, KeyRound } from 'lucide-react'
import { useCallback, useState } from 'react'
import { Button } from '../../components/button'
import { Choices } from '../../components/choices'
import { ConfirmDialog } from '../../components/dialog'
import { Fuse } from '../../components/fuse'
import { PageHeading } from '../../components/heading'
import { PagedList } from '../../components/load-more'
import { Meter } from '../../components/meter'
import { ErrorNotice, LoadState } from '../../components/notice'
import { AshMark, SealMark } from '../../components/seal-mark'
import { SHEET } from '../../components/sheet'
import { useI18n } from '../../i18n'
import { api, type AdminSealPage } from '../../lib/api'
import type { AdminSeal, SealFacts } from '../../lib/api-types'
import { useAction, useNow, usePages } from '../../lib/hooks'
import { accessText, burnText, secondsLeft, timeLeft, viewsText } from '../seals/facts'

type Status = SealFacts['status']

/** Under an hour, the time left is written in ember, as on the dashboard. */
const SOON = 3600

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
      <div className="sm:max-w-xs">
        <Choices
          legend={t('adminSeals.status')}
          value={status}
          onChange={setStatus}
          options={[
            { value: 'active', label: t('seals.active') },
            { value: 'burned', label: t('seals.burned') },
          ]}
        />
      </div>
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
      <div className="sm:max-w-xs">
        <Meter
          label={t('adminSeals.quota')}
          text={t('seals.quota', { used: size(data.usedBytes), quota: size(data.quotaBytes) })}
          used={data.usedBytes}
          max={data.quotaBytes}
        />
      </div>
      {data.seals.length === 0 && !list.hasMore && (
        <p className="rounded-sheet border border-dashed border-edge px-5 py-6 text-muted">
          {t(status === 'active' ? 'adminSeals.empty' : 'adminSeals.emptyBurned')}
        </p>
      )}
      {/* As on the dashboard: active seals lie on paper, burned ones are a record on the bare desk. */}
      <PagedList
        list={list}
        count={data.seals.length}
        className={`divide-y divide-line empty:hidden ${status === 'active' ? SHEET : 'border-y border-line'}`}
      >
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
  const AccessIcon = seal.access === 'public' ? Globe : KeyRound
  const soon = !burned && secondsLeft(seal.expiresAt, now) < SOON
  return (
    <li
      className={
        'grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-4 gap-y-3 py-4 -outline-offset-2 ' +
        (burned
          ? 'sm:grid-cols-[auto_minmax(0,1fr)_13rem] sm:px-2'
          : 'px-4 first:rounded-t-sheet last:rounded-b-sheet sm:px-6 lg:grid-cols-[auto_minmax(0,1fr)_11rem_20rem]')
      }
    >
      {burned ? <AshMark className="size-9" /> : <SealMark className="size-9" />}
      <div className="grid min-w-0 gap-0.5">
        <h2 className="flex flex-wrap items-baseline gap-x-3 text-base">
          <span className={`break-all ${burned ? 'text-muted' : ''}`}>{seal.owner}</span>
          <span className="font-mono text-sm font-normal text-muted">{t('adminSeals.id', { id: shortId })}</span>
        </h2>
        <p className="flex flex-wrap gap-x-4 gap-y-0.5 text-sm text-muted tabular-nums">
          <span className="inline-flex items-center gap-1.5">
            <AccessIcon aria-hidden className="size-4 shrink-0" />
            {accessText(seal, i18n)}
          </span>
          <span>{viewsText(seal, i18n)}</span>
          <span>{size(seal.sizeBytes)}</span>
          <span>{t('adminSeals.created', { time: dateTime(seal.createdAt) })}</span>
        </p>
      </div>
      {burned ? (
        <p className="col-start-2 grid text-sm text-muted sm:col-start-3">
          <span className="font-semibold">{burnText(seal, i18n, 'admin')}</span>
          {seal.burnedAt && (
            <time dateTime={seal.burnedAt} className="tabular-nums">
              {dateTime(seal.burnedAt)}
            </time>
          )}
        </p>
      ) : (
        <>
          <div className="col-start-2 grid gap-1.5 lg:col-start-3">
            <p className={`text-sm font-semibold tabular-nums ${soon ? 'text-ember-text' : ''}`}>
              {timeLeft(seal, now, i18n)}
            </p>
            <Fuse createdAt={seal.createdAt} expiresAt={seal.expiresAt} now={now} />
          </div>
          {/* Burning stands apart from the change that can be taken back: behind a rule, or on its own line. */}
          <div className="col-start-2 flex flex-wrap gap-x-3 gap-y-2 lg:col-start-4 lg:justify-end">
            <Button
              disabled={busy}
              onClick={onAccess}
              aria-label={t('adminSeals.accessFor', { action: accessAction, id: shortId })}
              className="flex-1 whitespace-nowrap"
            >
              {accessAction}
            </Button>
            <span className="flex border-line max-lg:flex-1 lg:border-l lg:pl-3">
              <Button
                disabled={busy}
                onClick={onBurn}
                aria-label={t('adminSeals.burnFor', { id: shortId })}
                className="max-lg:w-full"
              >
                <Flame aria-hidden className="text-ember" />
                {t('adminSeals.burn')}
              </Button>
            </span>
          </div>
        </>
      )}
    </li>
  )
}
