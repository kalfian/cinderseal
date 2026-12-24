import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { User } from '../lib/api-types'
import { renderRoutes, status } from '../test/render'
import { Layout } from './layout'

const routes = [
  {
    element: <Layout />,
    children: [
      { path: '/', element: <h1>home</h1> },
      { path: '/new', element: <h1>new</h1> },
    ],
  },
]

describe('header', () => {
  it('offers a new seal from every page but the one that makes it', async () => {
    const { router } = renderRoutes(routes, '/')
    expect(screen.getByRole('link', { name: 'New seal' })).toHaveAttribute('href', '/new')
    await router.navigate('/new')
    expect(await screen.findByRole('heading', { name: 'new' })).toBeVisible()
    expect(screen.queryByRole('link', { name: 'New seal' })).not.toBeInTheDocument()
  })

  it('offers it only to someone who can seal', () => {
    renderRoutes(routes, '/', null)
    expect(screen.queryByRole('link', { name: 'New seal' })).not.toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: 'Main' })).not.toBeInTheDocument()
  })

  it('holds it back until a temporary password is replaced', () => {
    const user: User = { ...status.user!, mustChangePassword: true }
    renderRoutes(routes, '/', user)
    expect(screen.queryByRole('link', { name: 'New seal' })).not.toBeInTheDocument()
  })

  it('names the menu after the account without repeating its initial', () => {
    renderRoutes(routes, '/')
    expect(screen.getByRole('button', { name: 'Menu, signed in as admin' })).toHaveTextContent(/^admin$/)
  })
})
