import { Bot, ChevronDown, KeyRound, LogOut, Plug, SlidersHorizontal, type LucideIcon } from 'lucide-react'
import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router'
import { Choices } from '../components/choices'
import { useI18n } from '../i18n'
import { applyTheme, savedTheme, type Theme } from '../lib/preferences'
import { useSession } from './session'

const ITEM =
  'flex min-h-11 w-full items-center gap-3 rounded-base px-3 text-left font-semibold transition-colors duration-100 hover:bg-flap -outline-offset-2'

/** Account, preferences and the way out, in one panel. */
export function Menu() {
  const { t } = useI18n()
  const { user } = useSession()
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const panelId = useId()
  const close = () => setOpen(false)

  useEffect(() => {
    if (!open) return
    const onPointer = (event: PointerEvent) => {
      if (!root.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', onPointer)
    return () => document.removeEventListener('pointerdown', onPointer)
  }, [open])

  return (
    <div
      ref={root}
      className="relative"
      onKeyDown={(event) => {
        if (event.key !== 'Escape' || !open) return
        setOpen(false)
        button.current?.focus()
      }}
      onBlur={(event) => {
        if (event.relatedTarget && !event.currentTarget.contains(event.relatedTarget)) setOpen(false)
      }}
    >
      <button
        ref={button}
        type="button"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        aria-label={user ? t('nav.menuFor', { username: user.username }) : t('nav.menu')}
        onClick={() => setOpen(!open)}
        className="flex min-h-11 min-w-11 items-center justify-center gap-2 rounded-base px-1 font-semibold transition-colors duration-100 hover:bg-flap aria-expanded:bg-flap sm:px-2"
      >
        {user ? (
          <>
            <Initial username={user.username} />
            <span className="hidden max-w-32 truncate lg:block">{user.username}</span>
          </>
        ) : (
          <SlidersHorizontal aria-hidden className="size-5" />
        )}
        <ChevronDown aria-hidden className={`hidden size-4 text-muted sm:block ${open ? 'rotate-180' : ''}`} />
      </button>
      {open && (
        <div
          id={panelId}
          className="absolute right-0 z-20 mt-2 grid w-[min(23rem,calc(100vw-2rem))] rounded-sheet bg-paper p-2 shadow-over motion-safe:animate-rise"
        >
          {user && <Account username={user.username} forced={user.mustChangePassword} close={close} />}
          <div className="grid gap-4 px-3 py-4">
            <Preferences />
          </div>
          <div className="border-t border-line pt-2">
            <Link to="/integrations" onClick={close} className={ITEM}>
              <Bot aria-hidden className="size-5 shrink-0 text-muted" />
              {t('mcp.title')}
            </Link>
            {user && (
              // A route rather than a direct call, so a page that is still showing a new seal can object.
              <MenuButton icon={LogOut} to="/logout" state={{ confirmed: true }} close={close}>
                {t('nav.logout')}
              </MenuButton>
            )}
          </div>
        </div>
      )}
    </div>
  )
}

/** The first letter is drawn by CSS, so it is decoration and not part of the button's text. */
function Initial({ username }: { username: string }) {
  return (
    <span
      aria-hidden="true"
      data-initial={[...username][0]}
      className="grid size-8 shrink-0 place-items-center rounded-full bg-ink text-sm font-bold text-paper uppercase before:content-[attr(data-initial)]"
    />
  )
}

function MenuButton({
  icon: Icon,
  to,
  state,
  close,
  children,
}: {
  icon: LucideIcon
  to: string
  state?: object
  close: () => void
  children: ReactNode
}) {
  const navigate = useNavigate()
  return (
    <button
      type="button"
      className={ITEM}
      onClick={() => {
        close()
        void navigate(to, { state })
      }}
    >
      <Icon aria-hidden className="size-5 shrink-0 text-muted" />
      {children}
    </button>
  )
}

function Account({ username, forced, close }: { username: string; forced: boolean; close: () => void }) {
  const { t } = useI18n()
  return (
    <div className="border-b border-line pb-2">
      <p className="flex items-center gap-3 px-3 py-3">
        <Initial username={username} />
        <span className="min-w-0">
          <span className="eyebrow block">{t('nav.signedInAs')}</span>
          <strong className="block break-all">{username}</strong>
        </span>
      </p>
      {!forced && (
        <>
          <MenuButton icon={KeyRound} to="/account/password" close={close}>
            {t('nav.password')}
          </MenuButton>
          <MenuButton icon={Plug} to="/account/api" close={close}>
            {t('nav.api')}
          </MenuButton>
        </>
      )}
    </div>
  )
}

function Preferences() {
  const { t, locale, setLocale } = useI18n()
  const [theme, setTheme] = useState<Theme>(savedTheme)
  return (
    <>
      <Choices
        legend={t('prefs.theme')}
        value={theme}
        onChange={(next) => {
          applyTheme(next)
          setTheme(next)
        }}
        options={[
          { value: 'system', label: t('prefs.theme.system') },
          { value: 'light', label: t('prefs.theme.light') },
          { value: 'dark', label: t('prefs.theme.dark') },
        ]}
      />
      <Choices
        legend={t('prefs.language')}
        value={locale}
        onChange={setLocale}
        options={[
          { value: 'en', label: <span lang="en">English</span> },
          { value: 'id', label: <span lang="id">Bahasa Indonesia</span> },
        ]}
      />
    </>
  )
}
