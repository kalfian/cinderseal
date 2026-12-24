import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from '../../lib/api'
import type { SealInfo, User } from '../../lib/api-types'
import { decryptSeal, deriveKeys } from '../../lib/crypto'
import { SealCryptoError } from '../../lib/crypto/types'
import { readTicket } from '../../lib/tickets'
import { renderRoutes } from '../../test/render'
import { OpenPage } from './page'

vi.mock('../../lib/crypto', async () => ({
  SealCryptoError: (await import('../../lib/crypto/types')).SealCryptoError,
  isValidLinkKey: (key: string) => key === 'LINKKEY',
  deriveLinkProof: vi.fn(async () => 'PROOF'),
  deriveKeys: vi.fn(),
  decryptSeal: vi.fn(),
}))

const info: SealInfo = {
  access: 'public',
  loginRequired: false,
  cryptoVersion: 1,
  salt: 'SALT',
  sizeBytes: 10,
  expiresAt: new Date(Date.now() + 3_600_000).toISOString(),
  viewsRemaining: 1,
  lockedUntil: null,
}
const ticket = { ticket: 'TICKET', ticketExpiresAt: new Date(Date.now() + 900_000).toISOString() }
const routes = [{ path: '/s/:id', element: <OpenPage /> }]
const open = (hash = '#LINKKEY', user: User | null = null) => renderRoutes(routes, `/s/seal1${hash}`, user)
type Actor = ReturnType<typeof open>['actor']

async function submit(actor: Actor, button = 'Break the seal') {
  await actor.type(await screen.findByLabelText('Seal password'), 'the password')
  await actor.click(screen.getByRole('button', { name: button }))
}

beforeEach(() => {
  vi.mocked(deriveKeys).mockResolvedValue({ openToken: 'OPEN', encKey: {} as CryptoKey })
  vi.mocked(decryptSeal).mockResolvedValue({ text: 'the secret', files: [new File(['a'], 'a.txt')] })
  vi.spyOn(api, 'openInfo').mockResolvedValue(info)
  vi.spyOn(api, 'unlock').mockResolvedValue(ticket)
  vi.spyOn(api, 'downloadBlob').mockResolvedValue(new ArrayBuffer(8))
})

describe('open page', () => {
  it('shows the facts without using a view, then opens', async () => {
    const { actor } = open()
    expect(await screen.findByText('1 view left')).toBeVisible()
    expect(api.unlock).not.toHaveBeenCalled()
    await submit(actor)
    expect(await screen.findByRole('heading', { name: 'Seal opened' })).toHaveFocus()
    expect(screen.getByText('the secret')).toBeVisible()
    expect(screen.getByRole('button', { name: 'Download a.txt' })).toBeVisible()
    expect(api.unlock).toHaveBeenCalledWith('seal1', { linkProof: 'PROOF', openToken: 'OPEN' })
    const stored = JSON.stringify({ ...sessionStorage, ...localStorage })
    expect(stored).toContain('TICKET')
    expect(stored).not.toMatch(/LINKKEY|the password/)
  })

  it('refuses a damaged link without asking the server', async () => {
    open('#nope')
    expect(await screen.findByRole('heading', { name: 'The link is incomplete' })).toBeVisible()
    expect(api.openInfo).not.toHaveBeenCalled()
  })

  it('refuses an unknown crypto version before asking for the password', async () => {
    vi.mocked(api.openInfo).mockResolvedValue({ ...info, cryptoVersion: 2 })
    open()
    expect(await screen.findByRole('heading', { name: 'This seal needs a newer CinderSeal' })).toBeVisible()
    expect(screen.queryByLabelText('Seal password')).not.toBeInTheDocument()
  })

  it('gives one answer for burned, unknown and wrong links', async () => {
    vi.mocked(api.openInfo).mockRejectedValue(new ApiError('seal_unavailable', 404))
    open()
    expect(await screen.findByRole('heading', { name: 'This seal cannot be opened' })).toBeVisible()
  })

  it('logs in inline and keeps the link', async () => {
    vi.mocked(api.openInfo).mockResolvedValueOnce({ ...info, loginRequired: true })
    vi.spyOn(api, 'login').mockResolvedValue({ user: { id: '1', username: 'sari', role: 'user', mustChangePassword: false } })
    const { actor, router } = open()
    await actor.type(await screen.findByLabelText('Username'), 'Sari')
    await actor.type(screen.getByLabelText('Password'), 'password')
    await actor.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByLabelText('Seal password')).toBeVisible()
    expect(api.login).toHaveBeenCalledWith({ username: 'sari', password: 'password' })
    expect(router.state.location.hash).toBe('#LINKKEY')
  })

  it('replaces a pending temporary password inline and keeps the link', async () => {
    vi.mocked(api.openInfo).mockResolvedValueOnce({ ...info, access: 'login', loginRequired: true })
    const user: User = { id: '1', username: 'sari', role: 'user', mustChangePassword: true }
    vi.spyOn(api, 'changePassword').mockResolvedValue({ user: { ...user, mustChangePassword: false } })
    const { actor, router } = open('#LINKKEY', user)
    await actor.type(await screen.findByLabelText('Temporary password'), 'temporary')
    await actor.type(screen.getByLabelText('New password'), 'my own one')
    await actor.type(screen.getByLabelText('Repeat the password'), 'my own one')
    await actor.click(screen.getByRole('button', { name: 'Change password' }))
    expect(await screen.findByLabelText('Seal password')).toBeVisible()
    expect(router.state.location.hash).toBe('#LINKKEY')
  })

  it('keeps the ticket when the download only needs a login', async () => {
    vi.mocked(api.downloadBlob).mockRejectedValueOnce(new ApiError('password_change_required', 403))
    const { actor } = open()
    await submit(actor)
    expect(await screen.findByRole('heading', { name: 'The download stopped' })).toBeVisible()
    expect(screen.getByRole('button', { name: 'Log in' })).toBeVisible()
    expect(readTicket('seal1')).not.toBeNull()
  })

  it('counts wrong passwords down and returns to the field', async () => {
    vi.mocked(api.unlock).mockRejectedValue(new ApiError('wrong_password', 403, { attemptsRemaining: 1 }))
    const { actor } = open()
    await submit(actor)
    expect(await screen.findByRole('alert')).toHaveTextContent('1 attempt left')
    expect(screen.getByLabelText('Seal password')).toHaveFocus()
  })

  it('shows the countdown when the last attempt locks the seal', async () => {
    vi.mocked(api.unlock).mockRejectedValue(new ApiError('wrong_password', 403, { attemptsRemaining: 0 }))
    const { actor } = open()
    await screen.findByLabelText('Seal password')
    vi.mocked(api.openInfo).mockResolvedValue({ ...info, lockedUntil: new Date(Date.now() + 900_000).toISOString() })
    await submit(actor)
    expect(await screen.findByRole('timer')).toHaveTextContent(/^1[45]:\d\d$/)
  })

  it('does not call a failed key derivation a wrong password', async () => {
    vi.mocked(deriveKeys).mockRejectedValue(new Error('worker failed'))
    const { actor } = open()
    await submit(actor)
    expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong')
    expect(api.unlock).not.toHaveBeenCalled()
  })

  it('retries a dropped download with the same ticket', async () => {
    vi.mocked(api.downloadBlob).mockRejectedValueOnce(new ApiError('network', 0))
    const { actor } = open()
    await submit(actor)
    await actor.click(await screen.findByRole('button', { name: 'Resume download' }))
    expect(await screen.findByText('the secret')).toBeVisible()
    expect(api.unlock).toHaveBeenCalledTimes(1)
    expect(vi.mocked(api.downloadBlob).mock.calls.map((call) => call[1])).toEqual(['TICKET', 'TICKET'])
  })

  it('reopens after a reload with the stored ticket, without a new view', async () => {
    sessionStorage.setItem('cinderseal.ticket.seal1', JSON.stringify({ ...ticket, salt: 'SALT', sizeBytes: 10 }))
    vi.mocked(decryptSeal).mockRejectedValueOnce(new SealCryptoError('decrypt_failed'))
    const { actor } = open()
    await submit(actor, 'Open again')
    expect(await screen.findByRole('alert')).toHaveTextContent('That did not open the seal')
    await submit(actor, 'Open again')
    expect(await screen.findByText('the secret')).toBeVisible()
    expect(api.openInfo).not.toHaveBeenCalled()
    expect(api.unlock).not.toHaveBeenCalled()
  })

  it('drops a ticket the server no longer accepts', async () => {
    vi.mocked(api.downloadBlob).mockRejectedValue(new ApiError('seal_unavailable', 404))
    const { actor } = open()
    await submit(actor)
    expect(await screen.findByText(/uses another view/)).toBeVisible()
    await waitFor(() => expect(readTicket('seal1')).toBeNull())
  })

  it('reports damaged data after an accepted password', async () => {
    vi.mocked(decryptSeal).mockRejectedValue(new SealCryptoError('decrypt_failed'))
    const { actor } = open()
    await submit(actor)
    expect(await screen.findByRole('heading', { name: 'The contents could not be decrypted' })).toBeVisible()
  })
})
