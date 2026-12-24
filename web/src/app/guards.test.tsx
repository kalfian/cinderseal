import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderRoutes, status } from '../test/render'
import { GuestOnly, RequireUser, safeNext } from './guards'

const routes = [
  { element: <RequireUser />, children: [{ path: '/seals/:id', element: <p>private</p> }] },
  { element: <GuestOnly />, children: [{ path: '/login', element: <p>login</p> }] },
]

describe('guards', () => {
  it('remembers where a signed-out visitor was going', async () => {
    const { router } = renderRoutes(routes, '/seals/1', null)
    expect(await screen.findByText('login')).toBeVisible()
    expect(router.state.location.search).toBe('?next=%2Fseals%2F1')
  })

  it('shows only the password change while one is required', () => {
    renderRoutes(routes, '/seals/1', { ...status.user!, mustChangePassword: true })
    expect(screen.getByRole('heading', { name: 'Choose your own password' })).toHaveFocus()
    expect(screen.queryByText('private')).not.toBeInTheDocument()
  })

  it('follows only paths inside the app', () => {
    expect(safeNext('/seals/1')).toBe('/seals/1')
    for (const next of [null, 'https://evil.example', '//evil.example', '/\\evil.example', 'javascript:alert(1)']) {
      expect(safeNext(next)).toBe('/')
    }
  })
})
