import { Plus } from 'lucide-react'
import { Link, NavLink, Outlet, useLocation } from 'react-router'
import { ButtonLink } from '../components/button'
import { SealMark } from '../components/seal-mark'
import { useI18n } from '../i18n'
import { Menu } from './menu'
import { useSession } from './session'

// The marker of the current tab sits on the lower edge of the header.
const TAB =
  'relative inline-flex min-h-11 items-center px-3 font-semibold text-muted transition-colors duration-100 hover:text-ink ' +
  'aria-[current=page]:text-ink after:absolute after:inset-x-3 after:-bottom-2.5 after:hidden after:h-[3px] after:rounded-t-full after:bg-wax-text ' +
  'aria-[current=page]:after:block'

export function Layout() {
  const { t } = useI18n()
  const { user } = useSession()
  const { pathname } = useLocation()
  const signedIn = user && !user.mustChangePassword
  return (
    <>
      <a
        href="#main"
        onClick={(event) => {
          // Moving focus by hand: a real #main navigation would replace the key in a seal link.
          event.preventDefault()
          document.getElementById('main')?.focus()
        }}
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-30 focus:rounded-base focus:bg-ink focus:px-4 focus:py-3 focus:font-semibold focus:text-paper"
      >
        {t('app.skip')}
      </a>
      <header className="border-b border-line">
        <div className="mx-auto flex min-h-16 max-w-5xl items-center gap-1 px-4 sm:gap-2 sm:px-6">
          <Link to="/" aria-label={t('app.home')} className="-ml-1 flex min-h-11 min-w-11 items-center gap-2.5 rounded-base px-1">
            <SealMark className="size-9" />
            <span className={`text-lg wordmark ${signedIn ? 'hidden md:block' : ''}`}>CinderSeal</span>
          </Link>
          {signedIn && (
            <nav aria-label={t('nav.label')} className="flex md:ml-5">
              <NavLink to="/" end className={TAB}>
                {t('nav.seals')}
              </NavLink>
              {user.role === 'admin' && (
                <NavLink to="/admin" className={TAB}>
                  {t('nav.admin')}
                </NavLink>
              )}
            </nav>
          )}
          <div className="ml-auto flex items-center gap-1 sm:gap-3">
            {/* The one thing people come here to do, a tap away from every page but its own. */}
            {signedIn && pathname !== '/new' && (
              <ButtonLink look="wax" to="/new" aria-label={t('seals.new')} className="max-sm:min-w-11 max-sm:px-0">
                <Plus aria-hidden />
                <span className="max-sm:hidden">{t('seals.new')}</span>
              </ButtonLink>
            )}
            <Menu />
          </div>
        </div>
      </header>
      <main id="main" tabIndex={-1} className="mx-auto max-w-5xl px-4 pt-8 pb-24 outline-none sm:px-6 sm:pt-12">
        <Outlet />
      </main>
    </>
  )
}
