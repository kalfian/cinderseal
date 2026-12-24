import { ScrollText, SlidersHorizontal, Stamp, Users, type LucideIcon } from 'lucide-react'
import { NavLink, Outlet } from 'react-router'
import { useI18n } from '../../i18n'

const PAGES = [
  ['users', Users],
  ['seals', Stamp],
  ['settings', SlidersHorizontal],
  ['audit', ScrollText],
] as const satisfies readonly (readonly [string, LucideIcon])[]

// The header has the underlined tabs. These are a level below, so they look like a choice: ink when chosen.
const PAGE =
  'flex min-h-11 items-center gap-2 rounded-base border border-line px-3 font-semibold text-muted transition-colors duration-100 ' +
  'hover:border-edge hover:bg-paper hover:text-ink sm:border-transparent sm:px-3.5 ' +
  'aria-[current=page]:border-ink aria-[current=page]:bg-ink aria-[current=page]:text-paper ' +
  'forced-colors:aria-[current=page]:bg-[Highlight] forced-colors:aria-[current=page]:text-[HighlightText]'

export function AdminLayout() {
  const { t } = useI18n()
  return (
    <div className="grid gap-8 sm:gap-10">
      <nav
        aria-labelledby="admin-nav"
        className="-mt-2 grid gap-x-5 gap-y-2 border-b border-line pb-4 sm:-mt-5 sm:flex sm:flex-wrap sm:items-center"
      >
        <p id="admin-nav" className="eyebrow">
          {t('admin.title')}
        </p>
        {/* On a phone the four pages are a block of two by two, each a full thumb target. */}
        <ul className="grid grid-cols-2 gap-2 sm:flex sm:flex-wrap sm:gap-1">
          {PAGES.map(([page, Icon]) => (
            <li key={page}>
              <NavLink to={`/admin/${page}`} className={PAGE}>
                <Icon aria-hidden className="size-[1.125rem] shrink-0" />
                <span className="min-w-0">{t(`admin.${page}`)}</span>
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <Outlet />
    </div>
  )
}
