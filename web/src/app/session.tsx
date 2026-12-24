import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { useI18n } from '../i18n'
import { api, setSessionErrorHandler } from '../lib/api'
import type { Status, User } from '../lib/api-types'
import { useLoad } from '../lib/hooks'
import { PageHeading } from '../components/heading'
import { LoadState } from '../components/notice'

interface Session {
  status: Status
  user: User | null
  /** True after the server ended a session that was in use, so the login page can say why. */
  ended: boolean
  signIn: (user: User) => void
  signOut: () => Promise<void>
  /** Reloads limits and the account, for example after an administrator changed them. */
  refresh: () => Promise<void>
}

export const SessionContext = createContext<Session | null>(null)

export function useSession(): Session {
  const session = useContext(SessionContext)
  if (!session) throw new Error('useSession needs a SessionProvider')
  return session
}

export function SessionProvider({ children }: { children: ReactNode }) {
  const { data: status, error, reload, setData } = useLoad(api.status)
  if (!status) return <Boot error={error} retry={reload} />
  return (
    <LoadedSession status={status} setStatus={setData}>
      {children}
    </LoadedSession>
  )
}

function Boot({ error, retry }: { error: unknown; retry: () => void }) {
  const { t } = useI18n()
  return (
    <main className="mx-auto max-w-xl px-4 py-16">
      {Boolean(error) && <PageHeading title={t('app.offline.title')} />}
      <LoadState error={error} retry={retry} />
    </main>
  )
}

function LoadedSession({
  status,
  setStatus,
  children,
}: {
  status: Status
  setStatus: (status: Status) => void
  children: ReactNode
}) {
  const [ended, setEnded] = useState(false)
  const setUser = useCallback(
    (user: User | null) => setStatus({ ...status, user, setupRequired: status.setupRequired && !user }),
    [status, setStatus],
  )

  useEffect(() => {
    setSessionErrorHandler((code) => {
      if (code === 'unauthorized') {
        setEnded(true)
        setUser(null)
      } else if (status.user) {
        setUser({ ...status.user, mustChangePassword: true })
      }
    })
    return () => setSessionErrorHandler(() => {})
  }, [status, setUser])

  const session = useMemo<Session>(
    () => ({
      status,
      user: status.user,
      ended,
      signIn: (user) => {
        setEnded(false)
        setUser(user)
      },
      signOut: async () => {
        await api.logout()
        setUser(null)
      },
      refresh: async () => setStatus(await api.status()),
    }),
    [status, ended, setUser, setStatus],
  )
  return <SessionContext value={session}>{children}</SessionContext>
}
