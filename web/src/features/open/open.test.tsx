import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from '../../lib/api'
import type { SealInfo, User } from '../../lib/api-types'
import { decryptSeal, deriveKeys } from '../../lib/crypto'
import { SealCryptoError } from '../../lib/crypto/types'
import { readTicket, type StoredTicket } from '../../lib/tickets'
import { wait } from '../../lib/wait'
import { renderRoutes } from '../../test/render'
import { OpenPage } from './page'

vi.mock('../../lib/crypto', async () => ({
  SealCryptoError: (await import('../../lib/crypto/types')).SealCryptoError,
  isValidLinkKey: (key: string) => key === 'LINKKEY',
  deriveLinkProof: vi.fn(async () => 'PROOF'),
  deriveKeys: vi.fn(),
  decryptSeal: vi.fn(),
}))

vi.mock('../../lib/wait', () => ({ wait: vi.fn(async () => {}) }))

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
const ticketExpiresAt = new Date(Date.now() + 900_000).toISOString()
const lost = new ApiError('network', 0)
/** The ticket sent with each unlock. */
const sentTickets = () => vi.mocked(api.unlock).mock.calls.map((call) => call[1].ticket)

function storeAsAfterReload(change: Partial<StoredTicket> = {}) {
  const ticket: StoredTicket = {
    ticket: 'TICKET',
    ticketExpiresAt,
    confirmed: true,
    lastView: true,
    salt: 'SALT',
    sizeBytes: 10,
    ...change,
  }
  sessionStorage.setItem('cinderseal.ticket.seal1', JSON.stringify(ticket))
}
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
  vi.spyOn(api, 'unlock').mockResolvedValue({ ticketExpiresAt })
  vi.spyOn(api, 'downloadBlob').mockResolvedValue(new ArrayBuffer(8))
})

describe('open page', () => {
  it('shows the facts without using a view, then opens', async () => {
    let stored = ''
    vi.mocked(api.unlock).mockImplementation(async () => {
      stored = JSON.stringify({ ...sessionStorage, ...localStorage })
      return { ticketExpiresAt }
    })
    const { actor } = open()
    expect(await screen.findByText('1 view left')).toBeVisible()
    expect(api.unlock).not.toHaveBeenCalled()
    await submit(actor)
    expect(await screen.findByRole('heading', { name: 'Seal opened' })).toHaveFocus()
    expect(screen.getByText('the secret')).toBeVisible()
    expect(screen.getByRole('button', { name: 'Download a.txt' })).toBeVisible()
    expect(api.unlock).toHaveBeenCalledWith('seal1', {
      linkProof: 'PROOF',
      openToken: 'OPEN',
      ticket: expect.stringMatching(/^[\w-]{43}$/) as string,
    })
    expect(stored).toContain(sentTickets()[0])
    expect(stored).not.toMatch(/LINKKEY|the password/)
    // Nothing is left for the next person at this browser once the last view has arrived.
    expect(sessionStorage).toHaveLength(0)
  })

  it('opens with one click when the link of a single-view seal holds the password', async () => {
    vi.mocked(api.openInfo).mockResolvedValue({ ...info, viewsRemaining: 1 })
    const { actor } = open('#LINKKEY.two%20words')
    await actor.click(await screen.findByRole('button', { name: 'Break the seal' }))
    expect(await screen.findByText('the secret')).toBeVisible()
    expect(deriveKeys).toHaveBeenCalledWith('LINKKEY', 'two words', expect.anything())
  })

  it('asks for the password after all when the one in the link is refused', async () => {
    vi.mocked(api.openInfo).mockResolvedValue({ ...info, viewsRemaining: 1 })
    vi.mocked(api.unlock).mockRejectedValueOnce(new ApiError('wrong_password', 403, { attemptsRemaining: 9 }))
    const { actor } = open('#LINKKEY.wrong-words')
    expect(screen.queryByLabelText('Seal password')).not.toBeInTheDocument()
    await actor.click(await screen.findByRole('button', { name: 'Break the seal' }))
    expect(await screen.findByLabelText('Seal password')).toHaveValue('')
  })

  it.each([null, 2])('ignores a password in the link of a seal with more views (%s)', async (viewsRemaining) => {
    vi.mocked(api.openInfo).mockResolvedValue({ ...info, viewsRemaining })
    open('#LINKKEY.some-words')
    expect(await screen.findByLabelText('Seal password')).toHaveValue('')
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
    const [sent] = sentTickets()
    expect(vi.mocked(api.downloadBlob).mock.calls.map((call) => call[1])).toEqual([sent, sent])
  })

  it('reopens after a reload with the stored ticket, without a new view', async () => {
    storeAsAfterReload()
    vi.mocked(decryptSeal).mockRejectedValueOnce(new SealCryptoError('decrypt_failed'))
    const { actor } = open()
    await submit(actor, 'Open again')
    expect(await screen.findByRole('alert')).toHaveTextContent('That did not open the seal')
    await submit(actor, 'Open again')
    expect(await screen.findByText('the secret')).toBeVisible()
    expect(api.openInfo).not.toHaveBeenCalled()
    expect(api.unlock).not.toHaveBeenCalled()
  })

  it('stores the ticket before sending it, and drops it when the password is refused', async () => {
    vi.mocked(api.unlock).mockImplementation(async (_id, { ticket }) => {
      expect(readTicket('seal1')).toMatchObject({ ticket, confirmed: false, salt: 'SALT' })
      throw new ApiError('wrong_password', 403, { attemptsRemaining: 9 })
    })
    const { actor } = open()
    await submit(actor)
    expect(await screen.findByRole('alert')).toHaveTextContent('9 attempts left')
    expect(readTicket('seal1')).toBeNull()
  })

  it.each(['seal_locked', 'seal_unavailable', 'login_required'])('drops the ticket on %s', async (code) => {
    vi.mocked(api.unlock).mockRejectedValue(new ApiError(code, 423))
    const { actor } = open()
    await submit(actor)
    await waitFor(() => expect(readTicket('seal1')).toBeNull())
    expect(api.unlock).toHaveBeenCalledTimes(1)
    expect(api.openInfo).toHaveBeenCalledTimes(2)
  })

  it('repeats an unanswered unlock with the same ticket', async () => {
    vi.mocked(api.unlock).mockRejectedValueOnce(lost).mockRejectedValueOnce(new ApiError('internal', 502))
    const { actor } = open()
    await submit(actor)
    expect(await screen.findByText('the secret')).toBeVisible()
    expect(sentTickets()).toHaveLength(3)
    expect(new Set(sentTickets()).size).toBe(1)
    expect(wait).toHaveBeenCalled()
  })

  it('keeps the ticket when a login is missing after a lost answer', async () => {
    vi.mocked(api.unlock).mockRejectedValueOnce(lost).mockRejectedValueOnce(new ApiError('login_required', 401))
    const { actor } = open()
    await submit(actor)
    expect(await screen.findByRole('button', { name: 'Log in' })).toBeVisible()
    expect(readTicket('seal1')).toMatchObject({ ticket: sentTickets()[0], confirmed: false })
  })

  it('offers a manual retry that finds out first whether the seal had opened', async () => {
    vi.mocked(api.unlock).mockRejectedValue(lost)
    const { actor } = open()
    await submit(actor)
    expect(await screen.findByRole('heading', { name: 'The server did not answer' })).toHaveFocus()
    expect(api.unlock).toHaveBeenCalledTimes(4)
    const [sent] = sentTickets()
    expect(readTicket('seal1')).toMatchObject({ ticket: sent, confirmed: false })
    await actor.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByText('the secret')).toBeVisible()
    expect(api.downloadBlob).toHaveBeenCalledWith('seal1', sent, 10, expect.anything())
    expect(api.unlock).toHaveBeenCalledTimes(4)
  })

  describe('after a reload with an unconfirmed ticket', () => {
    beforeEach(() => storeAsAfterReload({ confirmed: false }))

    it('sends the unlock with the same ticket when the seal had not opened', async () => {
      vi.mocked(api.downloadBlob).mockRejectedValueOnce(new ApiError('seal_unavailable', 404))
      const { actor } = open()
      expect(await screen.findByText(/last attempt was cut off/)).toBeVisible()
      await submit(actor, 'Open again')
      expect(await screen.findByText('the secret')).toBeVisible()
      expect(sentTickets()).toEqual(['TICKET'])
      expect(screen.getByText(/This is the last view/)).toBeVisible()
    })

    it('survives a mistyped password when the seal had opened', async () => {
      vi.mocked(decryptSeal).mockRejectedValueOnce(new SealCryptoError('decrypt_failed'))
      const { actor } = open()
      await submit(actor, 'Open again')
      expect(await screen.findByRole('alert')).toHaveTextContent('That did not open the seal')
      expect(readTicket('seal1')).toMatchObject({ ticket: 'TICKET', confirmed: true })
      await submit(actor, 'Open again')
      expect(await screen.findByText('the secret')).toBeVisible()
      expect(api.unlock).not.toHaveBeenCalled()
    })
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
