import { ChevronRight } from 'lucide-react'
import { useId } from 'react'
import { useNavigate } from 'react-router'
import { Acknowledge } from '../../components/acknowledge'
import { CopyButton } from '../../components/copy'
import { PageHeading } from '../../components/heading'
import { Notice } from '../../components/notice'
import { StampedSeal } from '../../components/seal-mark'
import { SHEET } from '../../components/sheet'
import { useI18n } from '../../i18n'
import { oneLink } from '../../lib/one-link'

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
  const single = maxViews === 1

  // They travel apart: each has its own sheet and its own copy button.
  const halves = (
    <div className="grid gap-4 md:grid-cols-2 md:gap-5">
      <Secret
        step={1}
        title={t('result.link')}
        hint={t('result.linkHint')}
        value={link}
        copyLabel={t('result.copyLink')}
      />
      <Secret
        step={2}
        title={t('result.password')}
        hint={t('result.passwordHint')}
        value={password}
        copyLabel={t('result.copyPassword')}
      />
    </div>
  )

  return (
    <div className="mx-auto grid max-w-3xl gap-7">
      <div className="flex items-center gap-4 sm:gap-6">
        <StampedSeal className="size-16 sm:size-24" />
        <PageHeading title={t('result.title')} className="min-w-0">
          <p>
            {maxViews === null
              ? t('result.burns', { time })
              : plural('result.burnsViews', maxViews, { time })}
          </p>
        </PageHeading>
      </div>
      <Notice tone="ember" title={t(single ? 'result.one.once' : 'result.once')}>
        <p>{t(single ? 'result.one.onceBody' : 'result.onceBody')}</p>
      </Notice>
      {single ? (
        <>
          <Secret
            title={t('result.one.title')}
            hint={t('result.one.hint')}
            value={oneLink(link, password)}
            copyLabel={t('result.one.copy')}
          />
          <details className="group">
            <summary className="flex min-h-11 w-fit list-none items-center gap-1.5 rounded-base font-semibold underline decoration-edge underline-offset-4 hover:decoration-ink [&::-webkit-details-marker]:hidden">
              <ChevronRight aria-hidden className="size-[1.125rem] shrink-0 text-muted group-open:rotate-90" />
              {t('result.one.separate')}
            </summary>
            <div className="pt-3">{halves}</div>
          </details>
        </>
      ) : (
        halves
      )}
      <Acknowledge
        label={t(single ? 'result.one.ack' : 'result.ack')}
        reminder={t(single ? 'result.one.ackFirst' : 'result.ackFirst')}
        leaveTitle={t('result.leave.title')}
        leaveBody={t('result.leave.body')}
        onDone={() => void navigate('/')}
      />
    </div>
  )
}

function Secret({
  step,
  title,
  hint,
  value,
  copyLabel,
}: {
  step?: number
  title: string
  hint: string
  value: string
  copyLabel: string
}) {
  const id = useId()
  return (
    <section
      aria-labelledby={id}
      className={`grid grid-rows-[auto_1fr_auto] gap-4 p-5 motion-safe:animate-rise sm:p-6 ${SHEET} ${step === 2 ? 'motion-safe:[animation-delay:90ms]' : ''}`}
    >
      <div className={step ? 'grid grid-cols-[auto_minmax(0,1fr)] gap-x-3' : 'grid gap-1'}>
        {step && (
          <span
            aria-hidden="true"
            className="row-span-2 mt-0.5 grid size-8 place-items-center rounded-full bg-ink text-sm font-bold text-paper tabular-nums"
          >
            {step}
          </span>
        )}
        <h2 id={id} className="text-lg">
          {title}
        </h2>
        <p className="text-sm text-muted">{hint}</p>
      </div>
      <code className="block self-start rounded-base bg-field px-3.5 py-3 font-mono text-sm break-all shadow-[inset_0_0_0_1px_var(--line)] select-all">
        {value}
      </code>
      <div className="flex flex-wrap gap-2">
        <CopyButton text={value} label={copyLabel} look="wax" className="w-full" />
      </div>
    </section>
  )
}
