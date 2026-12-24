import { render } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, type RouteObject } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { vi } from 'vitest'
import { SessionContext } from '../app/session'
import { I18nProvider } from '../i18n/provider'
import type { Status, User } from '../lib/api-types'

export const status: Status = {
  baseUrl: 'http://localhost:8080',
  setupRequired: false,
  registrationOpen: false,
  version: 'test',
  user: { id: 'u1', username: 'admin', role: 'admin', mustChangePassword: false },
  limits: {
    maxSealBytes: 1024,
    userQuotaBytes: 4096,
    maxFiles: 10,
    maxExpirySeconds: 2592000,
    defaultExpirySeconds: 86400,
    maxViews: 100,
  },
}

export function renderRoutes(routes: RouteObject[], path: string, user: User | null = status.user) {
  const session = {
    status: { ...status, user },
    user,
    ended: false,
    signIn: vi.fn(),
    signOut: vi.fn(),
    refresh: vi.fn(),
  }
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  render(
    <I18nProvider>
      <SessionContext value={session}>
        <RouterProvider router={router} />
      </SessionContext>
    </I18nProvider>,
  )
  return { router, session, actor: userEvent.setup() }
}
