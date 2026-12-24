import { useEffect, useState } from 'react'
import { Navigate, useLocation } from 'react-router'
import { Button, ButtonLink } from '../components/button'
import { PageHeading } from '../components/heading'
import { Loading, LoadState } from '../components/notice'
import { AshMark } from '../components/seal-mark'
import { useI18n } from '../i18n'
import { useSession } from './session'

export function NotFoundPage() {
  const { t } = useI18n()
  return (
    <div className="grid justify-items-start gap-6 sm:pt-6">
      <AshMark className="size-16" />
      <PageHeading title={t('notFound.title')}>{t('notFound.body')}</PageHeading>
      <ButtonLink to="/">{t('notFound.back')}</ButtonLink>
    </div>
  )
}

export function CrashPage() {
  const { t } = useI18n()
  return (
    <main className="mx-auto grid max-w-xl justify-items-start gap-6 px-4 py-16">
      <AshMark className="size-16" />
      <PageHeading title={t('app.crash.title')}>{t('app.crash.body')}</PageHeading>
      <Button look="wax" onClick={() => window.location.reload()}>{t('app.crash.reload')}</Button>
    </main>
  )
}

/** Reached only from the menu. A link from elsewhere has no state and logs nobody out. */
export function LogoutPage() {
  const { t } = useI18n()
  const { user, signOut } = useSession()
  const confirmed = Boolean((useLocation().state as { confirmed?: boolean } | null)?.confirmed)
  const [error, setError] = useState<unknown>()
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    if (confirmed && user) signOut().catch(setError)
    // Once per attempt: signing out changes the session, which must not sign out again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [attempt])
  if (!user) return <Navigate to="/login" replace />
  if (!confirmed) return <Navigate to="/" replace />
  if (!error) return <Loading>{t('logout.working')}</Loading>
  return (
    <LoadState
      error={error}
      retry={() => {
        setError(undefined)
        setAttempt(attempt + 1)
      }}
    />
  )
}
