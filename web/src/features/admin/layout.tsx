import { NavLink, Outlet } from 'react-router'
import { useI18n } from '../../i18n'

const PAGES = ['users', 'seals', 'settings', 'audit'] as const

export function AdminLayout() {
  const { t } = useI18n()
  return (
    <div className="grid gap-8">
      <nav aria-label={t('admin.title')} className="-mt-3 border-b border-line">
        <ul className="flex flex-wrap gap-x-6">
          {PAGES.map((page) => (
            <li key={page}>
              <NavLink
                to={`/admin/${page}`}
                className="-mb-px inline-flex min-h-11 min-w-11 items-center border-b-2 border-transparent font-semibold text-muted hover:text-ink aria-[current=page]:border-ink aria-[current=page]:text-ink"
              >
                {t(`admin.${page}`)}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <Outlet />
    </div>
  )
}
