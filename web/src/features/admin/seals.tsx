import { Flame } from 'lucide-react'
import { useState } from 'react'
import { Button } from '../../components/button'
import { ConfirmDialog } from '../../components/dialog'
import { PageHeading } from '../../components/heading'
import { Meter } from '../../components/meter'
import { ErrorNotice, LoadState } from '../../components/notice'
import { useI18n } from '../../i18n'
import { api } from '../../lib/api'
import type { AdminSeal } from '../../lib/api-types'
import { useAction, useLoad, useNow } from '../../lib/hooks'
import { accessText, burnText, timeLeft, viewsText } from '../seals/facts'

export function AdminSealsPage() {
  const { t, size } = useI18n()
  const { data, error, reload } = useLoad(api.admin.seals)
  const action = useAction()
  const now = useNow(15_000)
  const [asking, setAsking] = useState<{ seal: AdminSeal; about: 'burn' | 'public' }>()

  const active = data?.seals.filter((seal) => seal.status === 'active').length

  async function confirmed({ seal, about }: { seal: AdminSeal; about: 'burn' | 'public' }) {
    await (about === 'burn' ? api.admin.burnSeal(seal.id) : api.admin.setSealAccess(seal.id, 'public'))
    setAsking(undefined)
    reload()
  }

  return (
    <div className="grid gap-6">
      {/* A burned seal loses its buttons: the new key gives the focus back to the heading. */}
      <PageHeading key={active} title={t('admin.seals')}>{t('adminSeals.intro')}</PageHeading>
      <ErrorNotice error={action.error} />
      {data ? <ErrorNotice error={error} /> : <LoadState error={error} retry={reload} />}
      {data && (
        <>
          <div className="max-w-xs">
            <Meter
              label={t('adminSeals.quota')}
              text={t('seals.quota', { used: size(data.usedBytes), quota: size(data.quotaBytes) })}
              used={data.usedBytes}
              max={data.quotaBytes}
            />
          </div>
          {data.seals.length === 0 && <p className="text-muted">{t('adminSeals.empty')}</p>}
          <ul>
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
                  else void action.run(() => api.admin.setSealAccess(seal.id, 'login')).then(reload)
                }}
              />
            ))}
          </ul>
        </>
      )}
      {asking && (
        <ConfirmDialog
          title={
            asking.about === 'burn'
              ? t('adminSeals.burn.title', { owner: asking.seal.owner })
              : t('adminSeals.public.title')
          }
          body={
            asking.about === 'burn'
              ? t('detail.burn.body')
              : t('adminSeals.public.body', { owner: asking.seal.owner })
          }
          confirm={asking.about === 'burn' ? t('detail.burn.confirm') : t('adminSeals.makePublic')}
          look={asking.about === 'burn' ? 'ember' : 'wax'}
          onConfirm={() => confirmed(asking)}
          onClose={() => setAsking(undefined)}
        />
      )}
    </div>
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
