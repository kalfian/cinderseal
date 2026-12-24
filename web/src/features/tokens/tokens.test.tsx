import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from '../../lib/api'
import type { ApiToken } from '../../lib/api-types'
import { renderRoutes } from '../../test/render'
import { TokensPage } from './page'

const token: ApiToken = {
  id: 't1',
  name: 'Laptop agent',
  scopes: ['seals:read', 'seals:future'],
  createdAt: '2026-01-01T00:00:00Z',
  expiresAt: null,
  lastUsedAt: null,
}
const SECRET = 'cs_real-secret'

function open() {
  return renderRoutes(
    [
      { path: '/account/api', element: <TokensPage /> },
      { path: '/', element: <h1>dashboard</h1> },
    ],
    '/account/api',
  )
}

beforeEach(() => {
  vi.spyOn(api, 'tokens').mockResolvedValue({ tokens: [token] })
})

async function openForm() {
  const view = open()
  await screen.findByRole('heading', { name: 'Laptop agent' })
  await view.actor.click(screen.getByRole('button', { name: 'Create token' }))
  const dialog = within(screen.getByRole('dialog', { name: 'Create token' }))
  return { ...view, dialog }
}

describe('token list', () => {
  it('shows the facts, and an unknown scope as it is', async () => {
    open()
    expect(await screen.findByText('See your seals, seals:future')).toBeVisible()
    expect(screen.getByText('Does not expire')).toBeVisible()
    expect(screen.getByText('Never used')).toBeVisible()
  })

  it('revokes only after confirmation', async () => {
    const revoke = vi.spyOn(api, 'revokeToken').mockResolvedValue(undefined)
    const { actor } = open()
    await actor.click(await screen.findByRole('button', { name: 'Revoke Laptop agent' }))
    expect(revoke).not.toHaveBeenCalled()
    vi.mocked(api.tokens).mockResolvedValue({ tokens: [] })
    await actor.click(screen.getByRole('button', { name: 'Revoke token' }))
    expect(revoke).toHaveBeenCalledWith('t1')
    expect(await screen.findByText(/No tokens yet/)).toBeVisible()
    await waitFor(() => expect(screen.getByRole('heading', { level: 1 })).toHaveFocus())
  })
})

describe('creating a token', () => {
  it('defaults to 90 days without permission to open seals', async () => {
    const create = vi.spyOn(api, 'createToken').mockResolvedValue({ token, secret: SECRET })
    const { actor, dialog } = await openForm()
    expect(dialog.getByRole('checkbox', { name: /Open login-only seals/ })).not.toBeChecked()
    await actor.type(dialog.getByLabelText('Name'), ' CI ')
    await actor.type(dialog.getByLabelText('Your account password'), 'my own words')
    await actor.click(dialog.getByRole('button', { name: 'Create token' }))
    expect(create).toHaveBeenCalledWith({ name: 'CI', scopes: ['seals:read', 'seals:write'], expiresInDays: 90, currentPassword: 'my own words' })
  })

  it('needs a name, a permission and a valid number of days', async () => {
    const create = vi.spyOn(api, 'createToken')
    const { actor, dialog } = await openForm()
    await actor.click(dialog.getByRole('checkbox', { name: /See your seals/ }))
    await actor.click(dialog.getByRole('checkbox', { name: /Create and manage/ }))
    await actor.click(dialog.getByRole('radio', { name: 'Custom' }))
    await actor.clear(dialog.getByLabelText('Number of days'))
    await actor.type(dialog.getByLabelText('Number of days'), '366')
    await actor.click(dialog.getByRole('button', { name: 'Create token' }))
    expect(dialog.getByLabelText('Name')).toHaveFocus()
    expect(dialog.getByRole('group', { name: 'Permissions' })).toHaveAccessibleDescription(/at least one/)
    expect(dialog.getByLabelText('Number of days')).toHaveAccessibleDescription(/from 1 to 365/)
    expect(create).not.toHaveBeenCalled()
  })

  it('can create a token without expiry, and explains the token limit', async () => {
    const create = vi.spyOn(api, 'createToken').mockRejectedValue(new ApiError('token_limit', 409))
    const { actor, dialog } = await openForm()
    await actor.type(dialog.getByLabelText('Name'), 'CI')
    await actor.type(dialog.getByLabelText('Your account password'), 'my own words')
    await actor.click(dialog.getByRole('radio', { name: 'No expiry' }))
    await actor.click(dialog.getByRole('button', { name: 'Create token' }))
    expect(create.mock.calls[0]![0].expiresInDays).toBeNull()
    expect(await dialog.findByRole('alert')).toHaveTextContent('limit of 20 tokens')
  })

  it('shows the secret once, until it is acknowledged', async () => {
    vi.spyOn(api, 'createToken').mockResolvedValue({ token, secret: SECRET })
    const { actor, dialog, router } = await openForm()
    await actor.type(dialog.getByLabelText('Name'), 'CI')
    await actor.type(dialog.getByLabelText('Your account password'), 'my own words')
    await actor.click(dialog.getByRole('button', { name: 'Create token' }))
    await actor.click(await screen.findByRole('button', { name: 'Copy token' }))
    await expect(navigator.clipboard.readText()).resolves.toBe(SECRET)

    void router.navigate('/')
    await actor.click(await screen.findByRole('button', { name: 'Stay here' }))
    await actor.keyboard('{Escape}')
    await actor.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.getByText(SECRET)).toBeVisible()

    await actor.click(screen.getByRole('checkbox', { name: 'I have saved the token' }))
    await actor.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.queryByText(SECRET)).not.toBeInTheDocument()
    expect(JSON.stringify({ ...localStorage, ...sessionStorage })).not.toContain(SECRET)
  })
})

describe('MCP guide', () => {
  const origin = window.location.origin

  it('copies a command for each server and a configuration, all with a placeholder token', async () => {
    const { actor } = open()
    await screen.findByRole('heading', { name: 'Connect an AI agent' })
    const copied = async (button: string) => {
      await actor.click(screen.getByRole('button', { name: button }))
      return navigator.clipboard.readText()
    }
    expect(await copied('Copy address')).toBe(`${origin}/llms.txt`)
    expect(await copied('Copy server command')).toBe(
      `claude mcp add --transport http cinderseal ${origin}/mcp \\\n  --header "Authorization: Bearer cs_YOUR_TOKEN"`,
    )
    expect(await copied('Copy local command')).toBe(
      `claude mcp add cinderseal-local \\\n  -e CINDERSEAL_URL=${origin} -e CINDERSEAL_TOKEN=cs_YOUR_TOKEN \\\n  -- cinderseal mcp`,
    )
    expect(JSON.parse(await copied('Copy configuration'))).toEqual({
      mcpServers: {
        'cinderseal-local': {
          command: 'cinderseal',
          args: ['mcp'],
          env: { CINDERSEAL_URL: origin, CINDERSEAL_TOKEN: 'cs_YOUR_TOKEN' },
        },
      },
    })
  })

  it('says what each server can do, and what the AI provider sees', async () => {
    open()
    const remote = within(await screen.findByRole('region', { name: 'MCP endpoint of this server' }))
    expect(remote.getByText(/cannot create or open seals/)).toBeVisible()
    const local = within(screen.getByRole('region', { name: 'Local MCP server' }))
    expect(local.getByText(/also creates and opens seals/)).toBeVisible()
    expect(local.getByText(/No tool accepts or returns the contents/)).toBeVisible()
    expect(local.getByText(/CINDERSEAL_FILES_DIR/)).toBeVisible()
    expect(screen.getByText(/The AI provider sees/)).toBeVisible()
    expect(screen.getByText(/not your personal password or the contents/)).toBeVisible()
  })

  it('leads with the use case, then lists the ways from the easiest on', async () => {
    open()
    const guide = within(await screen.findByRole('region', { name: 'Connect an AI agent' }))
    expect(guide.getByText(/hand you a password without writing it into the chat/)).toBeVisible()
    expect(within(guide.getAllByRole('list')[0]!).getAllByRole('heading').map((heading) => heading.textContent)).toEqual([
      'Give the agent the address',
      'In a shell',
      'Local MCP server',
      'MCP endpoint of this server',
    ])
  })

  it('shows how to seal and open in a shell, with a placeholder token', async () => {
    const { actor } = open()
    const shell = within(await screen.findByRole('region', { name: 'In a shell' }))
    expect(shell.getByText(/address from CINDERSEAL_URL and the API token from CINDERSEAL_TOKEN/)).toBeVisible()
    expect(shell.getByText(/type your personal password/)).toBeVisible()
    expect(shell.getByText(/without showing it/)).toBeVisible()
    const copied = async (button: string) => {
      await actor.click(shell.getByRole('button', { name: button }))
      return navigator.clipboard.readText()
    }
    expect(await copied('Copy variables')).toBe(`export CINDERSEAL_URL=${origin} CINDERSEAL_TOKEN=cs_YOUR_TOKEN`)
    expect(await copied('Copy password commands')).toBe(
      'cinderseal password "$HOME/.cinderseal-password"\nexport CINDERSEAL_PASSWORD_FILE="$HOME/.cinderseal-password"',
    )
    expect(await copied('Copy seal command')).toBe("grep '^DB_PASSWORD=' .env | cinderseal seal")
    expect(await copied('Copy open command')).toBe("cinderseal open --dir <directory> '<link>'")
  })
})
