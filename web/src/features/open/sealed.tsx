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

export function Sealed({
  info,
  refusal,
  onUnlock,
  onSignedIn,
}: {
  info: SealInfo
  refusal?: Refusal
  onUnlock: (password: string) => void
  onSignedIn: () => void
}) {
  const { t, plural, size, duration } = useI18n()
  const now = useNow(15_000)
  return (
    <div className="grid gap-6">
      <PageHeading title={t('open.title')}>
        <p className="flex flex-wrap gap-x-5 tabular-nums">
          <span>{t('open.size', { size: size(info.sizeBytes) })}</span>
          <span>{t('open.burnsIn', { time: duration(secondsLeft(info.expiresAt, now)) })}</span>
          {info.viewsRemaining !== null && <span>{plural('open.viewsLeft', info.viewsRemaining)}</span>}
        </p>
      </PageHeading>
      {info.loginRequired ? (
        <InlineLogin onSignedIn={onSignedIn} />
      ) : (
        <SealPassword
          submitLabel={t('open.break')}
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
  onSubmit,
}: {
  ticket: StoredTicket
  wrong?: boolean
  error?: unknown
  onSubmit: (password: string) => void
}) {
  const { t, dateTime } = useI18n()
  return (
    <div className="grid gap-6">
      <PageHeading title={t('open.resume.title')}>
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
  fieldError,
  onSubmit,
  children,
}: {
  submitLabel: string
  note?: string
  fieldError?: string
  onSubmit: (password: string) => void
  children?: ReactNode
}) {
  const { t } = useI18n()
  const [password, setPassword] = useState('')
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
      <PasswordField
        label={t('open.password')}
        hint={t('open.passwordHint')}
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        error={errors?.password}
        autoComplete="off"
      />
      <div className="grid gap-3 sm:flex sm:items-center sm:gap-5">
        <Button type="submit" look="wax" className="min-h-13 px-7 text-lg">
          {submitLabel}
        </Button>
        {note && <p className="text-sm text-muted">{note}</p>}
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
      <PageHeading title={t('open.locked.title')}>{t('open.locked.body')}</PageHeading>
      <p role="timer" aria-label={t('open.locked.countdown')} className="display text-2xl tabular-nums">
        {formatCountdown(seconds)}
      </p>
    </div>
  )
}
