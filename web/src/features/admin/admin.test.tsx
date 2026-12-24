import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from '../../lib/api'
import type { AdminSeal, AdminUser, AuditEntry } from '../../lib/api-types'
import { renderRoutes } from '../../test/render'
import { AuditPage } from './audit'
import { AdminSealsPage } from './seals'
import { UsersPage } from './users'

const seal = (id: string, change: Partial<AdminSeal> = {}): AdminSeal => ({
  id,
  owner: `owner-${id}`,
  access: 'public',
  status: 'active',
  createdAt: '2026-01-01T00:00:00Z',
  expiresAt: '2099-01-01T00:00:00Z',
  sizeBytes: 1024,
  viewCount: 0,
  maxViews: null,
  burnedAt: null,
  burnReason: null,
  ...change,
})
const usage = { usedBytes: 3072, quotaBytes: 10240 }

describe('all seals', () => {
  beforeEach(() => {
    vi.spyOn(api.admin, 'seals').mockImplementation(async (status, before) => {
      if (status === 'burned') return { ...usage, seals: [seal('old', { status, burnReason: 'expired' })], next: null }
      return before
        ? { ...usage, seals: [seal('c')], next: null }
        : { ...usage, seals: [seal('a'), seal('b')], next: 'cursor' }
    })
  })
  const open = () => renderRoutes([{ path: '/', element: <AdminSealsPage /> }], '/')

  it('loads the next page, moves to the first new row and announces it', async () => {
    const { actor } = open()
    await actor.click(await screen.findByRole('button', { name: 'Load more' }))
    const row = (await screen.findByText('owner-c')).closest('li')
    expect(row).toHaveFocus()
    expect(screen.getByText('1 more loaded.')).toBeInTheDocument()
    expect(api.admin.seals).toHaveBeenLastCalledWith('active', 'cursor')
    expect(screen.queryByRole('button', { name: 'Load more' })).not.toBeInTheDocument()
  })

  it('keeps the button and its focus when loading more fails', async () => {
    const { actor } = open()
    const more = await screen.findByRole('button', { name: 'Load more' })
    vi.mocked(api.admin.seals).mockRejectedValueOnce(new ApiError('network', 0))
    await actor.click(more)
    expect(await screen.findByRole('alert')).toHaveTextContent('No connection')
    expect(more).toHaveFocus()
  })

  it('switches to burned seals', async () => {
    const { actor } = open()
    await screen.findByText('owner-a')
    await actor.click(screen.getByRole('radio', { name: 'Burned' }))
    expect(await screen.findByText('owner-old')).toBeVisible()
    expect(screen.queryByText('owner-a')).not.toBeInTheDocument()
  })

  it('removes a burned seal and keeps the pages loaded so far', async () => {
    vi.spyOn(api.admin, 'burnSeal').mockResolvedValue({ seal: seal('a', { status: 'burned' }) })
    const { actor } = open()
    await actor.click(await screen.findByRole('button', { name: 'Load more' }))
    await screen.findByText('owner-c')
    await actor.click(screen.getByRole('button', { name: 'Burn seal a' }))
    await actor.click(screen.getByRole('button', { name: 'Burn it' }))
    await waitFor(() => expect(screen.queryByText('owner-a')).not.toBeInTheDocument())
    expect(screen.getByText('owner-c')).toBeVisible()
    expect(screen.getByText('2 KB of 10 KB used')).toBeVisible()
    expect(screen.getByRole('heading', { level: 1 })).toHaveFocus()
  })
})

it('loads more of the audit log', async () => {
  const entry = (id: number): AuditEntry => ({
    id,
    at: '2026-01-01T00:00:00Z',
    actor: `actor-${id}`,
    action: 'seal_burned',
    target: '',
    detail: '',
  })
  vi.spyOn(api.admin, 'audit').mockImplementation(async (before) =>
    before === '2' ? { entries: [entry(1)], next: null } : { entries: [entry(2)], next: '2' },
  )
  const { actor } = renderRoutes([{ path: '/', element: <AuditPage /> }], '/')
  await actor.click(await screen.findByRole('button', { name: 'Load more' }))
  expect((await screen.findByText('actor-1')).closest('li')).toHaveFocus()
  expect(screen.getByText('actor-2')).toBeVisible()
})

it('replaces a password only after explaining what that ends', async () => {
  const user: AdminUser = {
    id: 'u2',
    username: 'sari',
    role: 'user',
    mustChangePassword: false,
    disabled: false,
    createdAt: '2026-01-01T00:00:00Z',
    lastLoginAt: null,
    temporaryPasswordExpiresAt: null,
    activeSeals: 0,
    usedBytes: 0,
  }
  vi.spyOn(api.admin, 'users').mockResolvedValue({ users: [user] })
  const reroll = vi.spyOn(api.admin, 'rerollUser').mockResolvedValue({ user, temporaryPassword: 'temp-pass' })
  const { actor } = renderRoutes([{ path: '/', element: <UsersPage /> }], '/')
  await actor.click(await screen.findByRole('button', { name: 'Manage sari' }))
  await actor.click(screen.getByRole('button', { name: 'New temporary password' }))
  const dialog = within(screen.getByRole('dialog', { name: 'Replace the password of sari?' }))
  expect(dialog.getByText(/all sessions of this user end, and their API tokens are revoked/)).toBeVisible()
  expect(reroll).not.toHaveBeenCalled()
  await actor.click(dialog.getByRole('button', { name: 'Replace password' }))
  expect(await screen.findByText('temp-pass')).toBeVisible()
})
