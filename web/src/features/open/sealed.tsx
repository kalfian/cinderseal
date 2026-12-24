import { Archive, Eye, Flame, type LucideIcon } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { PasswordField } from '../../components/field'
import { Form } from '../../components/form'
import { PageHeading } from '../../components/heading'
import { ErrorNotice, Notice } from '../../components/notice'
import { useI18n } from '../../i18n'
import type { SealInfo } from '../../lib/api-types'
import { formatCountdown } from '../../lib/format'
import { useNow } from '../../lib/hooks'
import type { StoredTicket } from '../../lib/tickets'
import { ChangePasswordForm } from '../auth/change-password'
import { LoginForm } from '../auth/login-form'
import { secondsLeft } from '../seals/facts'
import type { Refusal } from './machine'

/** Under the seal, headings sit on the centre line of the envelope. Forms stay left-aligned. */
export const CENTER = 'justify-items-center text-center'

export function Sealed({
  info,
  refusal,
  linkPassword,
  onUnlock,
  onSignedIn,
}: {
  info: SealInfo
  refusal?: Refusal
  /** The password, if the link holds it. */
  linkPassword?: string
  onUnlock: (password: string) => void
  onSignedIn: () => void
}) {
  const { t, plural, size, duration } = useI18n()
  const now = useNow(15_000)
  return (
    <div className="grid gap-6">
      <div className="grid justify-items-center gap-4">
        <PageHeading className={CENTER} title={t('open.title')} />
        <ul className="flex flex-wrap justify-center gap-2 text-sm tabular-nums">
          <Fact icon={Flame} ember>
            {t('open.burnsIn', { time: duration(secondsLeft(info.expiresAt, now)) })}
          </Fact>
          {info.viewsRemaining !== null && <Fact icon={Eye}>{plural('open.viewsLeft', info.viewsRemaining)}</Fact>}
          <Fact icon={Archive}>{t('open.size', { size: size(info.sizeBytes) })}</Fact>
        </ul>
      </div>
      {info.loginRequired ? (
        <InlineLogin onSignedIn={onSignedIn} />
      ) : (
        <SealPassword
          submitLabel={t('open.break')}
          known={linkPassword}
          note={info.viewsRemaining === null ? undefined : t('open.usesView')}
          fieldError={
            refusal?.kind === 'wrong_password' ? plural('open.wrongPassword', refusal.attemptsRemaining) : undefined
          }
          onSubmit={onUnlock}
        >
          {refusal?.kind === 'error' && <ErrorNotice error={refusal.error} />}
          {refusal?.kind === 'ticket_expired' && <Notice>{t('open.expiredTicket')}</Notice>}
        </SealPassword>
      )}
    </div>
  )
}

function Fact({ icon: Icon, ember = false, children }: { icon: LucideIcon; ember?: boolean; children: ReactNode }) {
  return (
    <li className="inline-flex items-center gap-1.5 rounded-full bg-flap px-3 py-1 font-semibold shadow-[inset_0_0_0_1px_var(--line)]">
      <Icon aria-hidden className={`size-4 shrink-0 ${ember ? 'text-ember' : 'text-muted'}`} />
      {children}
    </li>
  )
}

/** Logging in happens here, not on /login, so the key in the address bar is never at risk. */
export function InlineLogin({ onSignedIn }: { onSignedIn: () => void }) {
  const { t } = useI18n()
  const { user } = useSession()
  if (user?.mustChangePassword) {
    return (
      <div className="grid gap-5">
        <Notice>{t('password.forced.intro')}</Notice>
        <ChangePasswordForm forced onSuccess={onSignedIn} />
      </div>
    )
  }
  return (
    <div className="grid gap-5">
      <Notice>{t('open.login')}</Notice>
      <LoginForm onSuccess={onSignedIn} />
    </div>
  )
}

export function Resume({
  ticket,
  wrong,
  error,
  linkPassword,
  onSubmit,
}: {
  ticket: StoredTicket
  wrong?: boolean
  error?: unknown
  linkPassword?: string
  onSubmit: (password: string) => void
}) {
  const { t, dateTime } = useI18n()
  return (
    <div className="grid gap-6">
      <PageHeading className={CENTER} title={t('open.resume.title')}>
        {ticket.confirmed ? (
          <>
            {t('open.resume.body')} {t('open.resume.until', { time: dateTime(ticket.ticketExpiresAt) })}
          </>
        ) : (
          t('open.resume.unconfirmed')
        )}
      </PageHeading>
      <SealPassword
        submitLabel={t('open.resume.submit')}
        known={linkPassword}
        fieldError={wrong ? t('open.resume.wrong') : undefined}
        onSubmit={onSubmit}
      >
        <ErrorNotice error={error} />
      </SealPassword>
    </div>
  )
}

function SealPassword({
  submitLabel,
  note,
  known,
  fieldError,
  onSubmit,
  children,
}: {
  submitLabel: string
  note?: string
  /** Opens without asking, unless it was refused. */
  known?: string
  fieldError?: string
  onSubmit: (password: string) => void
  children?: ReactNode
}) {
  const { t } = useI18n()
  const ask = !known || Boolean(fieldError)
  const [password, setPassword] = useState(ask ? '' : known)
  // Truthy on mount when the last password was refused, which puts the focus back in the field.
  const [errors, setErrors] = useState<{ password?: string } | undefined>(fieldError ? { password: fieldError } : undefined)
  return (
    <Form
      errors={errors}
      onSubmit={() => {
        if (password) onSubmit(password)
        else setErrors({ password: t('invalid.required') })
      }}
    >
      {children}
      {fieldError && (
        <p role="alert" className="sr-only">
          {fieldError}
        </p>
      )}
      {ask && (
        <PasswordField
          label={t('open.password')}
          hint={t('open.passwordHint')}
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          error={errors?.password}
          autoComplete="off"
        />
      )}
      <div className="grid gap-3">
        {/* Says why nothing is asked, so a missing field does not look like a mistake. */}
        {!ask && <p className="text-center text-muted">{t('open.linkHolds')}</p>}
        <Button type="submit" look="wax" size="lg">
          {submitLabel}
        </Button>
        {note && <p className="text-center text-sm text-muted">{note}</p>}
      </div>
    </Form>
  )
}

export function Locked({ until, onEnd }: { until: string; onEnd: () => void }) {
  const { t } = useI18n()
  const seconds = secondsLeft(until, useNow(1000))
  const over = seconds <= 0
  useEffect(() => {
    if (over) onEnd()
  }, [over, onEnd])
  return (
    <div className="grid gap-6">
      <PageHeading className={CENTER} title={t('open.locked.title')}>{t('open.locked.body')}</PageHeading>
      <p
        role="timer"
        aria-label={t('open.locked.countdown')}
        className="justify-self-center rounded-base bg-ember-wash px-5 py-3 font-mono text-2xl font-semibold text-ember-text"
      >
        {formatCountdown(seconds)}
      </p>
    </div>
  )
}
