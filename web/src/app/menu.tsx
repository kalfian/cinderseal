import { ChevronDown, SlidersHorizontal } from 'lucide-react'
import { useEffect, useId, useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { Button, TextLink } from '../components/button'
import { Choices } from '../components/choices'
import { useI18n } from '../i18n'
import { applyTheme, savedTheme, type Theme } from '../lib/preferences'
import { useSession } from './session'

/** Language, theme and account in one panel. */
export function Menu() {
  const { t } = useI18n()
  const { user } = useSession()
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const panelId = useId()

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
        className="flex min-h-11 min-w-11 items-center justify-center gap-2 rounded-base px-2 font-semibold hover:bg-flap"
      >
        <SlidersHorizontal aria-hidden className="size-5" />
        {user && <span className="hidden max-w-40 truncate sm:block">{user.username}</span>}
        <ChevronDown aria-hidden className={`hidden size-4 text-muted sm:block ${open ? 'rotate-180' : ''}`} />
      </button>
      {open && (
        <div
          id={panelId}
          className="absolute right-0 z-20 mt-1 grid w-[min(20rem,calc(100vw-2rem))] gap-5 rounded-base border border-line bg-paper p-4 shadow-over"
        >
          {user && <Account username={user.username} forced={user.mustChangePassword} close={() => setOpen(false)} />}
          <Preferences />
          <TextLink to="/integrations" onClick={() => setOpen(false)} className="justify-self-start text-sm">
            {t('mcp.title')}
          </TextLink>
        </div>
      )}
    </div>
  )
}

function Account({ username, forced, close }: { username: string; forced: boolean; close: () => void }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  function go(path: string, state?: object) {
    close()
    void navigate(path, { state })
  }
  return (
    <div className="grid gap-3 border-b border-line pb-5">
      <p className="text-sm text-muted">
        {t('nav.signedInAs')} <strong className="block text-base break-all text-ink">{username}</strong>
      </p>
      <div className="flex flex-wrap gap-2">
        {!forced && (
          <>
            <Button onClick={() => go('/account/password')}>{t('nav.password')}</Button>
            <Button onClick={() => go('/account/api')}>{t('nav.api')}</Button>
          </>
        )}
        {/* A route rather than a direct call, so a page that is still showing a new seal can object. */}
        <Button onClick={() => go('/logout', { confirmed: true })}>{t('nav.logout')}</Button>
      </div>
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
