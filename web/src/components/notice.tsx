import { CircleAlert, Flame, Info } from 'lucide-react'
import type { ReactNode } from 'react'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { Button } from './button'

type Tone = 'info' | 'error' | 'ember'

const TONES: Record<Tone, { box: string; icon: string; Icon: typeof Info }> = {
  info: { box: 'bg-flap shadow-[inset_0_0_0_1px_var(--line)]', icon: 'text-muted', Icon: Info },
  error: { box: 'bg-wash', icon: 'text-wax-text', Icon: CircleAlert },
  // Something that will be gone: shown once, last view, about to burn.
  ember: { box: 'bg-ember-wash', icon: 'text-ember-text', Icon: Flame },
}

export function Notice({ tone = 'info', title, children }: { tone?: Tone; title?: string; children: ReactNode }) {
  const { box, icon, Icon } = TONES[tone]
  return (
    <div role={tone === 'error' ? 'alert' : 'status'} className={`flex gap-3 rounded-base px-3.5 py-3 ${box}`}>
      <Icon aria-hidden className={`mt-0.5 size-5 shrink-0 ${icon}`} />
      <div className="min-w-0">
        {title && <p className="font-semibold">{title}</p>}
        {children}
      </div>
    </div>
  )
}

export function ErrorNotice({ error }: { error: unknown }) {
  const i18n = useI18n()
  return error ? <Notice tone="error">{errorText(error, i18n)}</Notice> : null
}

/** Something is on its way: a glowing ember and what is being waited for. */
export function Loading({ children }: { children: ReactNode }) {
  return (
    <p role="status" className="flex items-center gap-3 py-8 text-muted">
      <span aria-hidden="true" className="relative grid size-3 place-items-center">
        <span className="absolute size-3 rounded-full bg-ember/40 motion-safe:animate-ping" />
        <span className="size-2 rounded-full bg-ember" />
      </span>
      {children}
    </p>
  )
}

/** First load of a page or section: nothing to show yet, or a failure with a way out. */
export function LoadState({ error, retry }: { error: unknown; retry: () => void }) {
  const { t } = useI18n()
  if (!error) return <Loading>{t('app.loading')}</Loading>
  return (
    <div className="grid justify-items-start gap-4 py-4">
      <ErrorNotice error={error} />
      <Button onClick={retry}>{t('app.retry')}</Button>
    </div>
  )
}

/** A page or list with nothing in it yet: what belongs here, and the way to add it. */
export function EmptyState({
  art,
  title,
  children,
  action,
}: {
  art?: ReactNode
  title: string
  children: ReactNode
  action?: ReactNode
}) {
  return (
    <section className="grid justify-items-start gap-x-10 gap-y-6 rounded-sheet border border-dashed border-edge px-6 py-8 sm:grid-cols-[auto_minmax(0,1fr)] sm:items-center sm:px-10 sm:py-12">
      {art}
      <div className="grid justify-items-start gap-5">
        <div className="grid gap-2">
          <h2 className="display text-xl">{title}</h2>
          <p className="max-w-[52ch] text-muted">{children}</p>
        </div>
        {action}
      </div>
    </section>
  )
}
