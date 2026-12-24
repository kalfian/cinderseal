import { ArrowLeft, Flame, Pencil } from 'lucide-react'
import { useCallback, useState, type ReactNode } from 'react'
import { useParams } from 'react-router'
import { Button, TextLink } from '../../components/button'
import { ConfirmDialog } from '../../components/dialog'
import { Fuse } from '../../components/fuse'
import { PageHeading } from '../../components/heading'
import { ErrorNotice, LoadState, Notice } from '../../components/notice'
import { useI18n } from '../../i18n'
import { api } from '../../lib/api'
import type { Seal, SealEvent } from '../../lib/api-types'
import { useLoad, useNow } from '../../lib/hooks'
import { EditDialog } from './edit-dialog'
import { accessText, burnText, timeLeft, viewsText } from './facts'

export function DetailPage() {
  const { t } = useI18n()
  const { id = '' } = useParams()
  const load = useCallback(() => api.seal(id), [id])
  const { data, error, reload } = useLoad(load)
  return (
    <div className="grid gap-6">
      <TextLink to="/" className="justify-self-start">
        <ArrowLeft aria-hidden className="size-[1.125rem]" />
        {t('detail.back')}
      </TextLink>
      {data ? (
        <>
          <ErrorNotice error={error} />
          {/* Burning removes the focused button, so the page starts over at its heading. */}
          <Detail key={data.seal.status} seal={data.seal} events={data.events} reload={reload} />
        </>
      ) : (
        <LoadState error={error} retry={reload} />
      )}
    </div>
  )
}

function Detail({ seal, events, reload }: { seal: Seal; events: SealEvent[]; reload: () => void }) {
  const i18n = useI18n()
  const { t, size, dateTime } = i18n
  const now = useNow(15_000)
  const [dialog, setDialog] = useState<'edit' | 'burn'>()
  const [saved, setSaved] = useState(false)
  const burned = seal.status === 'burned'

  function done(changed: boolean) {
    setDialog(undefined)
    setSaved(changed)
    reload()
  }

  return (
    <div className="grid gap-8">
      <PageHeading title={seal.label || t('seal.unlabelled')}>
        <p className="tabular-nums">{burned ? burnText(seal, i18n) : timeLeft(seal, now, i18n)}</p>
      </PageHeading>
      <Fuse createdAt={seal.createdAt} expiresAt={seal.expiresAt} now={now} burned={burned} />
      {saved && <Notice>{t('detail.saved')}</Notice>}
      <div className="grid gap-10 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] md:gap-16">
        <div className="grid content-start gap-6">
          <dl className="grid">
            <Fact term={t('detail.access')}>{accessText(seal, i18n)}</Fact>
            <Fact term={t('detail.views')}>{viewsText(seal, i18n)}</Fact>
            <Fact term={t('detail.size')}>{size(seal.sizeBytes)}</Fact>
            <Fact term={t('detail.created')}>{dateTime(seal.createdAt)}</Fact>
            <Fact term={t('detail.expires')}>{dateTime(seal.expiresAt)}</Fact>
            {seal.burnedAt && <Fact term={t('detail.burnedAt')}>{dateTime(seal.burnedAt)}</Fact>}
          </dl>
          {!burned && (
            <>
              <div className="flex flex-wrap gap-3">
                <Button onClick={() => setDialog('edit')}>
                  <Pencil aria-hidden />
                  {t('detail.edit')}
                </Button>
                <Button onClick={() => setDialog('burn')}>
                  <Flame aria-hidden className="text-ember" />
                  {t('detail.burn')}
                </Button>
              </div>
              <p className="text-sm text-muted">{t('detail.noLink')}</p>
            </>
          )}
        </div>
        <History events={events} />
      </div>
      {dialog === 'edit' && <EditDialog seal={seal} onClose={() => setDialog(undefined)} onSaved={() => done(true)} />}
      {dialog === 'burn' && (
        <ConfirmDialog
          title={t('detail.burn.title')}
          body={t('detail.burn.body')}
          confirm={
            <>
              <Flame aria-hidden />
              {t('detail.burn.confirm')}
            </>
          }
          onConfirm={async () => {
            await api.burnSeal(seal.id)
            done(false)
          }}
          onClose={() => setDialog(undefined)}
        />
      )}
    </div>
  )
}

function Fact({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[minmax(6.5rem,1fr)_2fr] gap-4 border-b border-line py-2.5">
      <dt className="text-muted">{term}</dt>
      <dd className="tabular-nums">{children}</dd>
    </div>
  )
}

function History({ events }: { events: SealEvent[] }) {
  const { t, dateTime } = useI18n()
  function describe({ type, detail }: SealEvent) {
    const access = type === 'admin_access_changed' && (detail === 'public' || detail === 'login')
    return access ? `${t(`event.${type}`)}: ${t(`seal.access.${detail}`)}` : t(`event.${type}`)
  }
  return (
    <section className="grid content-start gap-3">
      <h2 className="text-lg">{t('detail.events')}</h2>
      <ol className="grid">
        {events.map((event, index) => (
          <li key={index} className="grid border-b border-line py-2.5">
            <span>{describe(event)}</span>
            <time dateTime={event.at} className="text-sm text-muted tabular-nums">
              {dateTime(event.at)}
            </time>
          </li>
        ))}
      </ol>
    </section>
  )
}
