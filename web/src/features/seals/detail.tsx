import { ArrowLeft, Flame, Pencil } from 'lucide-react'
import { useCallback, useState, type ReactNode } from 'react'
import { useParams } from 'react-router'
import { Button, TextLink } from '../../components/button'
import { ConfirmDialog } from '../../components/dialog'
import { Fuse } from '../../components/fuse'
import { PageHeading, SectionHeading } from '../../components/heading'
import { ErrorNotice, LoadState, Notice } from '../../components/notice'
import { AshMark, SealMark } from '../../components/seal-mark'
import { Sheet } from '../../components/sheet'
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
    <div className="grid gap-5">
      <TextLink to="/" className="-mt-3 justify-self-start text-muted hover:text-ink">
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
      <div className="flex items-center gap-4 sm:gap-5">
        {burned ? (
          <AshMark className="size-12 shrink-0 sm:size-16" />
        ) : (
          <SealMark className="size-12 shrink-0 sm:size-16" />
        )}
        <PageHeading title={seal.label || t('seal.unlabelled')} className="min-w-0">
          {burned && <p>{burnText(seal, i18n)}</p>}
        </PageHeading>
      </div>
      {saved && <Notice>{t('detail.saved')}</Notice>}
      <div className="grid gap-10 md:grid-cols-[minmax(0,3fr)_minmax(0,2fr)] md:gap-12">
        <div className="grid content-start gap-4">
          <Sheet className="grid gap-6 p-5 sm:p-7">
            {!burned && (
              <div className="grid gap-3">
                <p className="display text-xl tabular-nums">{timeLeft(seal, now, i18n)}</p>
                <Fuse createdAt={seal.createdAt} expiresAt={seal.expiresAt} now={now} />
              </div>
            )}
            <dl className="grid grid-cols-2 gap-x-6 gap-y-5">
              {burned && seal.burnedAt && <Fact term={t('detail.burnedAt')}>{dateTime(seal.burnedAt)}</Fact>}
              <Fact term={t('detail.expires')}>{dateTime(seal.expiresAt)}</Fact>
              <Fact term={t('detail.views')}>{viewsText(seal, i18n)}</Fact>
              <Fact term={t('detail.size')}>{size(seal.sizeBytes)}</Fact>
              <Fact term={t('detail.access')}>{accessText(seal, i18n)}</Fact>
              <Fact term={t('detail.created')}>{dateTime(seal.createdAt)}</Fact>
            </dl>
            {!burned && (
              <div className="flex flex-wrap gap-3 border-t border-line pt-5">
                <Button onClick={() => setDialog('edit')} className="max-sm:flex-1">
                  <Pencil aria-hidden />
                  {t('detail.edit')}
                </Button>
                <Button onClick={() => setDialog('burn')} className="max-sm:flex-1">
                  <Flame aria-hidden className="text-ember" />
                  {t('detail.burn')}
                </Button>
              </div>
            )}
          </Sheet>
          {!burned && <p className="text-sm text-muted">{t('detail.noLink')}</p>}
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
    <div className="grid content-start gap-0.5">
      <dt className="eyebrow">{term}</dt>
      <dd className="font-semibold tabular-nums">{children}</dd>
    </div>
  )
}

/** Newest first, as a line of marks: the top one is where the seal stands now. */
function History({ events }: { events: SealEvent[] }) {
  const { t, dateTime } = useI18n()
  function describe({ type, detail }: SealEvent) {
    const access = type === 'admin_access_changed' && (detail === 'public' || detail === 'login')
    return access ? `${t(`event.${type}`)}: ${t(`seal.access.${detail}`)}` : t(`event.${type}`)
  }
  return (
    <section aria-labelledby="seal-history" className="grid content-start gap-4">
      <SectionHeading id="seal-history">{t('detail.events')}</SectionHeading>
      <ol className="grid">
        {events.map((event, index) => (
          <li
            key={index}
            className="relative grid pb-5 pl-6 before:absolute before:top-2 before:left-0 before:size-2.5 before:rounded-full before:bg-edge first:before:bg-ink after:absolute after:top-6 after:bottom-0 after:left-1 after:w-0.5 after:rounded-full after:bg-line last:pb-0 last:after:hidden"
          >
            <span className="font-semibold">{describe(event)}</span>
            <time dateTime={event.at} className="text-sm text-muted tabular-nums">
              {dateTime(event.at)}
            </time>
          </li>
        ))}
      </ol>
    </section>
  )
}
