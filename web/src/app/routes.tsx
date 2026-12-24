import { Navigate, type RouteObject } from 'react-router'
import { ChangePasswordPage } from '../features/auth/change-password'
import { LoginPage } from '../features/auth/login'
import { RegisterPage } from '../features/auth/register'
import { SetupPage } from '../features/auth/setup'
import { DashboardPage } from '../features/seals/dashboard'
import { CrashPage, LogoutPage, NotFoundPage } from './fallbacks'
import { GuestOnly, RequireAdmin, RequireUser } from './guards'
import { Layout } from './layout'

export const routes: RouteObject[] = [
  {
    element: <Layout />,
    errorElement: <CrashPage />,
    // Shown only while the first page's chunk loads.
    hydrateFallbackElement: <></>,
    children: [
      { path: 's/:id', lazy: async () => ({ Component: (await import('../features/open/page')).OpenPage }) },
      {
        path: 'integrations',
        lazy: async () => ({ Component: (await import('../features/tokens/integrations')).IntegrationsPage }),
      },
      { path: 'logout', element: <LogoutPage /> },
      {
        element: <GuestOnly />,
        children: [
          { path: 'setup', element: <SetupPage /> },
          { path: 'login', element: <LoginPage /> },
          { path: 'register', element: <RegisterPage /> },
        ],
      },
      {
        element: <RequireUser />,
        children: [
          { index: true, element: <DashboardPage /> },
          { path: 'new', lazy: async () => ({ Component: (await import('../features/create/page')).CreatePage }) },
          {
            path: 'seals/:id',
            lazy: async () => ({ Component: (await import('../features/seals/detail')).DetailPage }),
          },
          { path: 'account/password', element: <ChangePasswordPage /> },
          {
            path: 'account/api',
            lazy: async () => ({ Component: (await import('../features/tokens/page')).TokensPage }),
          },
          {
            path: 'admin',
            element: <RequireAdmin />,
            children: [
              {
                lazy: async () => ({ Component: (await import('../features/admin/layout')).AdminLayout }),
                children: [
                  { index: true, element: <Navigate to="users" replace /> },
                  {
                    path: 'users',
                    lazy: async () => ({ Component: (await import('../features/admin/users')).UsersPage }),
                  },
                  {
                    path: 'seals',
                    lazy: async () => ({ Component: (await import('../features/admin/seals')).AdminSealsPage }),
                  },
                  {
                    path: 'settings',
                    lazy: async () => ({ Component: (await import('../features/admin/settings')).SettingsPage }),
                  },
                  {
                    path: 'audit',
                    lazy: async () => ({ Component: (await import('../features/admin/audit')).AuditPage }),
                  },
                ],
              },
            ],
          },
        ],
      },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
]
