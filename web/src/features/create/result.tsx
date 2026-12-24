import { useId } from 'react'
import { useNavigate } from 'react-router'
import { Acknowledge } from '../../components/acknowledge'
import { CopyButton } from '../../components/copy'
import { PageHeading } from '../../components/heading'
import { useI18n } from '../../i18n'

export interface SealedResult {
  link: string
  password: string
  expiresInSeconds: number
  maxViews: number | null
}

/** The only place the link and password ever appear together. They live in memory and nowhere else. */
export function Result({ link, password, expiresInSeconds, maxViews }: SealedResult) {
  const { t, plural, duration } = useI18n()
  const navigate = useNavigate()
  const time = duration(expiresInSeconds)

  return (
    <div className="grid max-w-2xl gap-8">
      <PageHeading title={t('result.title')}>
        <p>
          {maxViews === null
            ? t('result.burns', { time })
            : plural('result.burnsViews', maxViews, { time })}
        </p>
      </PageHeading>
      <div className="rounded-base bg-wash px-4 py-3">
        <p className="font-semibold">{t('result.once')}</p>
        <p>{t('result.onceBody')}</p>
      </div>
      <Secret title={t('result.link')} hint={t('result.linkHint')} value={link} copyLabel={t('result.copyLink')} />
      <Secret
        title={t('result.password')}
        hint={t('result.passwordHint')}
        value={password}
        copyLabel={t('result.copyPassword')}
      />
      <Acknowledge
        label={t('result.ack')}
        reminder={t('result.ackFirst')}
        leaveTitle={t('result.leave.title')}
        leaveBody={t('result.leave.body')}
        onDone={() => void navigate('/')}
      />
    </div>
  )
}

function Secret({ title, hint, value, copyLabel }: { title: string; hint: string; value: string; copyLabel: string }) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="grid gap-3">
      <div>
        <h2 id={id} className="text-lg">
          {title}
        </h2>
        <p className="text-muted">{hint}</p>
      </div>
      <div className="flex flex-wrap items-center gap-3 rounded-base bg-paper p-3 shadow-sheet sm:pl-4">
        <code className="min-w-0 flex-1 basis-60 font-mono break-all select-all">{value}</code>
        <CopyButton text={value} label={copyLabel} look="wax" className="max-sm:w-full" />
      </div>
    </section>
  )
}
