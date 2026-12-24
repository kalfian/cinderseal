import { screen, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { routes } from '../../app/routes'
import { api } from '../../lib/api'
import { renderRoutes } from '../../test/render'

const ADDRESS = `${window.location.origin}/llms.txt`

describe('integrations page', () => {
  it('shows the guide without a session or any token request', async () => {
    const tokens = vi.spyOn(api, 'tokens')
    const { actor } = renderRoutes(routes, '/integrations', null)
    const focused = await screen.findByRole('heading', { level: 1, name: 'Integrations' })
    await waitFor(() => expect(focused).toHaveFocus())
    const field = screen.getByLabelText('Give this address to your AI agent')
    expect(field).toHaveValue(ADDRESS)
    expect(field).toHaveAccessibleDescription(/no secrets.*never into the chat/)
    await actor.click(screen.getByRole('button', { name: 'Copy address' }))
    await expect(navigator.clipboard.readText()).resolves.toBe(ADDRESS)
    expect(screen.getByRole('button', { name: 'Copy server command' })).toBeVisible()
    expect(tokens).not.toHaveBeenCalled()
  })

  it('leads to the tokens, and the login remembers that', async () => {
    const { actor, router } = renderRoutes(routes, '/integrations', null)
    await actor.click(await screen.findByRole('link', { name: 'Create a token' }))
    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeVisible()
    expect(router.state.location.search).toBe('?next=%2Faccount%2Fapi')
  })

  it('is linked from the login page and the menu', async () => {
    const { actor, router } = renderRoutes(routes, '/login', null)
    expect(await screen.findByRole('link', { name: 'Connect an AI agent' })).toHaveAttribute('href', '/integrations')
    await actor.click(screen.getByRole('button', { name: 'Menu' }))
    await actor.click(screen.getAllByRole('link', { name: 'Connect an AI agent' })[0]!)
    expect(await screen.findByRole('heading', { name: 'Integrations' })).toBeVisible()
    expect(router.state.location.pathname).toBe('/integrations')
    expect(screen.queryByRole('group', { name: 'Theme' })).not.toBeInTheDocument()
  })
})
