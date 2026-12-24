import { screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { api } from '../../lib/api'
import type { Seal } from '../../lib/api-types'
import { renderRoutes } from '../../test/render'
import { DashboardPage } from './dashboard'

const HOUR = 3_600_000
const at = (ms: number) => new Date(Date.now() + ms).toISOString()

function seal(facts: Partial<Seal>): Seal {
  return {
    id: 'one',
    label: 'Door code',
    access: 'login',
    status: 'active',
    createdAt: at(-HOUR),
    expiresAt: at(5 * HOUR),
    sizeBytes: 2048,
    viewCount: 0,
    maxViews: null,
    burnedAt: null,
    burnReason: null,
    ...facts,
  }
}

function open(seals: Seal[]) {
  vi.spyOn(api, 'seals').mockResolvedValue({ seals, usedBytes: 2048, quotaBytes: 4096 })
  return renderRoutes([{ path: '/', element: <DashboardPage /> }], '/')
}

describe('dashboard', () => {
  it('leads an empty account to its first seal', async () => {
    open([])
    expect(await screen.findByRole('heading', { name: 'Nothing sealed yet' })).toBeVisible()
    expect(screen.getByRole('link', { name: 'Create your first seal' })).toHaveAttribute('href', '/new')
    expect(screen.queryByRole('progressbar')).not.toBeInTheDocument()
  })

  it('keeps active seals and burned records apart, each row leading to its seal', async () => {
    open([
      seal({}),
      seal({ id: 'two', label: '', status: 'burned', burnedAt: at(-HOUR), burnReason: 'views', viewCount: 1, maxViews: 1 }),
    ])
    const active = within(await screen.findByRole('region', { name: /^Active/ }))
    expect(active.getByRole('link', { name: 'Door code' })).toHaveAttribute('href', '/seals/one')
    expect(active.getByText(/^4 hours, 59 minutes left$|^5 hours left$/)).toBeVisible()
    const burned = within(screen.getByRole('region', { name: /^Burned/ }))
    expect(burned.getByRole('link', { name: 'No label' })).toHaveAttribute('href', '/seals/two')
    expect(burned.getByText('All views used')).toBeVisible()
    expect(burned.queryByText(/left$/)).not.toBeInTheDocument()
    expect(screen.getByRole('progressbar', { name: 'Storage used' })).toHaveValue(2048)
  })

  it('says so when everything has burned', async () => {
    open([seal({ status: 'burned', burnedAt: at(-HOUR), burnReason: 'expired' })])
    expect(await screen.findByText('No active seals. Everything you made has burned.')).toBeVisible()
  })
})
