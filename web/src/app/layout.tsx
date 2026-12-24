import { Link, NavLink, Outlet } from 'react-router'
import { SealMark } from '../components/seal-mark'
import { useI18n } from '../i18n'
import { Menu } from './menu'
import { useSession } from './session'

const TAB =
  'inline-flex min-h-11 items-center px-3 font-semibold underline-offset-8 decoration-2 hover:underline ' +
  'aria-[current=page]:underline aria-[current=page]:decoration-wax-text'

export function Layout() {
  const { t } = useI18n()
  const { user } = useSession()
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
      <header className="border-b border-line bg-paper">
        <div className="mx-auto flex min-h-16 max-w-5xl items-center gap-1 px-4 sm:gap-3 sm:px-6">
          <Link to="/" aria-label={t('app.home')} className="mr-auto flex min-h-11 min-w-11 items-center gap-2.5 rounded-base">
            <SealMark className="size-9" />
            <span className={`text-lg wordmark ${signedIn ? 'hidden sm:block' : ''}`}>CinderSeal</span>
          </Link>
          {signedIn && (
            <nav aria-label={t('nav.label')} className="flex">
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
          <Menu />
        </div>
      </header>
      <main id="main" tabIndex={-1} className="mx-auto max-w-5xl px-4 pt-8 pb-20 outline-none sm:px-6 sm:pt-12">
        <Outlet />
      </main>
    </>
  )
}
