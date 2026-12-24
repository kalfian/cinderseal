import { CircleAlert, Info } from 'lucide-react'
import type { ReactNode } from 'react'
import { useI18n } from '../i18n'
import { errorText } from '../lib/errors'
import { Button } from './button'

export function Notice({ tone = 'info', children }: { tone?: 'info' | 'error'; children: ReactNode }) {
  const Icon = tone === 'error' ? CircleAlert : Info
  return (
    <div
      role={tone === 'error' ? 'alert' : 'status'}
      className={`flex gap-2.5 rounded-base px-3 py-2.5 ${tone === 'error' ? 'bg-wash' : 'border border-line bg-paper'}`}
    >
      <Icon aria-hidden className={`mt-0.5 size-5 shrink-0 ${tone === 'error' ? 'text-wax-text' : 'text-muted'}`} />
      <div className="min-w-0">{children}</div>
    </div>
  )
}

export function ErrorNotice({ error }: { error: unknown }) {
  const i18n = useI18n()
  return error ? <Notice tone="error">{errorText(error, i18n)}</Notice> : null
}

/** First load of a page or section: nothing to show yet, or a failure with a way out. */
export function LoadState({ error, retry }: { error: unknown; retry: () => void }) {
  const { t } = useI18n()
  if (!error) {
    return (
      <p role="status" className="py-8 text-muted">
        {t('app.loading')}
      </p>
    )
  }
  return (
    <div className="grid justify-items-start gap-4 py-4">
      <ErrorNotice error={error} />
      <Button onClick={retry}>{t('app.retry')}</Button>
    </div>
  )
}
