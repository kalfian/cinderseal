import { Navigate, Outlet, useLocation, useSearchParams } from 'react-router'
import { ChangePasswordPage } from '../features/auth/change-password'
import { useSession } from './session'

/** Only paths inside this app, so a crafted login link cannot lead elsewhere. */
export function safeNext(next: string | null): string {
  return next && /^\/(?![/\\])/.test(next) ? next : '/'
}

export function RequireUser() {
  const { status, user } = useSession()
  const { pathname } = useLocation()
  if (status.setupRequired) return <Navigate to="/setup" replace />
  if (!user) {
    const next = pathname === '/' || pathname === '/logout' ? '' : `?next=${encodeURIComponent(pathname)}`
    return <Navigate to={`/login${next}`} replace />
  }
  if (user.mustChangePassword) return <ChangePasswordPage forced />
  return <Outlet />
}

export function RequireAdmin() {
  const { user } = useSession()
  return user?.role === 'admin' ? <Outlet /> : <Navigate to="/" replace />
}

export function GuestOnly() {
  const { status, user } = useSession()
  const { pathname } = useLocation()
  const [params] = useSearchParams()
  if (user) return <Navigate to={safeNext(params.get('next'))} replace />
  if (status.setupRequired !== (pathname === '/setup')) {
    return <Navigate to={status.setupRequired ? '/setup' : '/login'} replace />
  }
  return <Outlet />
}
