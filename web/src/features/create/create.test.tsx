import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from '../../lib/api'
import type { Seal, User } from '../../lib/api-types'
import { encryptSeal } from '../../lib/crypto'
import { renderRoutes, status } from '../../test/render'
import { CreatePage } from './page'

vi.mock('../../lib/crypto', () => ({
  generatePassword: vi.fn(() => 'auto-pass-word'),
  encryptSeal: vi.fn(),
}))

const LINK = 'http://localhost:3000/s/seal1#LINKKEY'

function open() {
  return renderRoutes(
    [
      { path: '/new', element: <CreatePage /> },
      { path: '/', element: <h1>dashboard</h1> },
    ],
    '/new',
  )
}

beforeEach(() => {
  vi.mocked(encryptSeal).mockResolvedValue({
    linkKey: 'LINKKEY',
    salt: 'SALT',
    linkProofHash: 'LPH',
    openTokenHash: 'OTH',
    blob: new Blob(['x']),
  })
})

describe('create form', () => {
  it('defaults to login-only, 24 hours, no view limit and a hidden generated password', async () => {
    const create = vi.spyOn(api, 'createSeal').mockResolvedValue({ seal: { id: 'seal1' } as Seal })
    const { actor } = open()
    expect(screen.getByRole('radio', { name: /People with an account/ })).toBeChecked()
    expect(screen.getByLabelText('Password')).toHaveAttribute('type', 'password')
    await actor.type(screen.getByLabelText('Text'), 'hello')
    await actor.click(screen.getByRole('button', { name: 'Seal it' }))
    await screen.findByRole('heading', { name: 'Sealed' })
    expect(encryptSeal).toHaveBeenCalledWith({ text: 'hello', files: [] }, 'auto-pass-word')
    expect(create.mock.calls[0]![0]).toEqual({
      cryptoVersion: 1,
      label: '',
      access: 'login',
      maxViews: null,
      expiresInSeconds: 86400,
      salt: 'SALT',
      linkProofHash: 'LPH',
      openTokenHash: 'OTH',
    })
  })

  it('refuses an empty letter and a short manual password, and focuses the first problem', async () => {
    const { actor } = open()
    await actor.click(screen.getByRole('radio', { name: 'Choose my own' }))
    await actor.type(screen.getByLabelText('Password'), 'short')
    await actor.click(screen.getByRole('button', { name: 'Seal it' }))
    expect(screen.getByLabelText('Text')).toHaveFocus()
    expect(screen.getByLabelText('Text')).toHaveAccessibleDescription(/Write something/)
    expect(screen.getByLabelText('Password')).toHaveAccessibleDescription(/at least 8 characters/)
    expect(encryptSeal).not.toHaveBeenCalled()
    await actor.type(screen.getByLabelText('Text'), 'now there is text')
    expect(screen.getByLabelText('Text')).toBeValid()
  })

  it('takes dropped files and can remove them', async () => {
    const { actor } = open()
    const files = [new File(['abc'], 'a.txt'), new File(['d'], 'b.txt')]
    fireEvent.drop(screen.getByRole('region', { name: 'Letter' }), { dataTransfer: { files, types: ['Files'] } })
    expect(screen.getByText('4 bytes of 1 KB')).toBeVisible()
    await actor.click(screen.getByRole('button', { name: 'Remove a.txt' }))
    expect(screen.queryByText('a.txt')).not.toBeInTheDocument()
    expect(screen.getByText('1 byte of 1 KB')).toBeVisible()
  })

  it('keeps the letter and offers a login when the session has ended', async () => {
    vi.spyOn(api, 'createSeal').mockRejectedValue(new ApiError('unauthorized', 401))
    const { actor } = open()
    await actor.type(screen.getByLabelText('Text'), 'keep me')
    await actor.click(screen.getByRole('button', { name: 'Seal it' }))
    expect(await screen.findByRole('dialog', { name: 'Log in to finish sealing' })).toBeVisible()
    expect(screen.getByLabelText('Text')).toHaveValue('keep me')
  })

  it('replaces a temporary password inside the dialog, so the letter survives', async () => {
    const create = vi.spyOn(api, 'createSeal').mockRejectedValueOnce(new ApiError('unauthorized', 401))
    create.mockResolvedValue({ seal: { id: 'seal1' } as Seal })
    const user: User = { id: 'u1', username: 'admin', role: 'admin', mustChangePassword: true }
    vi.spyOn(api, 'login').mockResolvedValue({ user })
    vi.spyOn(api, 'changePassword').mockResolvedValue({ user: { ...user, mustChangePassword: false } })
    const { actor, session } = open()
    await actor.type(screen.getByLabelText('Text'), 'keep me')
    await actor.click(screen.getByRole('button', { name: 'Seal it' }))
    const login = within(await screen.findByRole('dialog', { name: 'Log in to finish sealing' }))
    await actor.type(login.getByLabelText('Username'), 'admin')
    await actor.type(login.getByLabelText('Password'), 'temporary')
    await actor.click(login.getByRole('button', { name: 'Log in' }))

    const change = within(await screen.findByRole('dialog', { name: 'Choose your own password' }))
    expect(session.signIn).not.toHaveBeenCalled()
    await actor.type(change.getByLabelText('Temporary password'), 'temporary')
    await actor.type(change.getByLabelText('New password'), 'my own one')
    await actor.type(change.getByLabelText('Repeat the password'), 'my own one')
    await actor.click(change.getByRole('button', { name: 'Change password' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(session.signIn).toHaveBeenCalledWith({ ...user, mustChangePassword: false })
    expect(screen.getByLabelText('Text')).toHaveValue('keep me')
    await actor.click(screen.getByRole('button', { name: 'Seal it' }))
    expect(await screen.findByRole('heading', { name: 'Sealed' })).toBeVisible()
  })

  it('asks before an unsent letter is thrown away, and only then', async () => {
    const { actor, router } = open()
    await actor.type(screen.getByLabelText(/^Label/), 'x')
    void router.navigate('/')
    const dialog = within(await screen.findByRole('dialog', { name: 'Discard this letter?' }))
    await actor.click(dialog.getByRole('button', { name: 'Stay here' }))
    expect(screen.getByLabelText(/^Label/)).toHaveValue('x')
    await actor.clear(screen.getByLabelText(/^Label/))
    void router.navigate('/')
    expect(await screen.findByText('dashboard')).toBeVisible()
  })

  it('says beside the button what sealing will do, and only while the rules are valid', async () => {
    const { actor } = open()
    expect(screen.getByText(/^Burns after 1 day\.$/)).toBeVisible()
    expect(screen.getByText('Login required.')).toBeInTheDocument()
    await actor.click(screen.getByRole('radio', { name: '1 view' }))
    await actor.click(screen.getByRole('radio', { name: /Anyone with the link and password/ }))
    expect(screen.getByText(/^Burns after 1 day or 1 view, whichever comes first\.$/)).toBeVisible()
    expect(screen.getByText('Anyone with link and password.')).toBeInTheDocument()
    await actor.click(screen.getAllByRole('radio', { name: 'Custom' })[1]!)
    await actor.clear(screen.getByLabelText('Number of views'))
    expect(screen.queryByText(/^Burns after/)).not.toBeInTheDocument()
  })

  it('explains itself without a secure context', () => {
    Object.assign(window, { isSecureContext: false })
    try {
      open()
      expect(screen.getByRole('heading', { name: 'Encryption is not available here' })).toBeVisible()
    } finally {
      Object.assign(window, { isSecureContext: true })
    }
  })
})

describe('result screen', () => {
  async function seal() {
    vi.spyOn(api, 'createSeal').mockResolvedValue({ seal: { id: 'seal1' } as Seal })
    const view = open()
    await view.actor.type(screen.getByLabelText('Text'), 'hello')
    await view.actor.click(screen.getByRole('button', { name: 'Seal it' }))
    await screen.findByRole('heading', { name: 'Sealed' })
    return view
  }

  it('copies link and password separately', async () => {
    const { actor } = await seal()
    await actor.click(screen.getByRole('button', { name: 'Copy link' }))
    await expect(navigator.clipboard.readText()).resolves.toBe(LINK)
    await actor.click(screen.getByRole('button', { name: 'Copy password' }))
    await expect(navigator.clipboard.readText()).resolves.toBe('auto-pass-word')
  })

  it('never shows a password that the user chose', async () => {
    vi.spyOn(api, 'createSeal').mockResolvedValue({ seal: { id: 'seal1' } as Seal })
    const { actor } = open()
    await actor.type(screen.getByLabelText('Text'), 'hello')
    await actor.click(screen.getByRole('radio', { name: 'Choose my own' }))
    await actor.type(screen.getByLabelText('Password'), 'several plain words')
    await actor.click(screen.getByRole('button', { name: 'Seal it' }))
    expect(await screen.findByText(LINK)).toBeVisible()
    expect(document.body.innerHTML).not.toContain('several plain words')
    expect(screen.queryByRole('button', { name: 'Copy password' })).not.toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: 'I have saved the link and know the password' })).toBeInTheDocument()
  })

  it('links to the configured address when the page is open under another one', async () => {
    const { baseUrl } = status
    status.baseUrl = 'https://seal.example.com'
    try {
      await seal()
      expect(screen.getByText('https://seal.example.com/s/seal1#LINKKEY')).toBeVisible()
    } finally {
      status.baseUrl = baseUrl
    }
  })

  it('stays until the acknowledgement is given', async () => {
    const { actor, router } = await seal()
    await actor.click(screen.getByRole('button', { name: 'Done' }))
    const box = screen.getByRole('checkbox', { name: 'I have saved the link and the password' })
    expect(box).toHaveFocus()
    expect(box).toHaveAccessibleDescription(/Tick the box/)
    await actor.click(box)
    await actor.click(screen.getByRole('button', { name: 'Done' }))
    await waitFor(() => expect(router.state.location.pathname).toBe('/'))
  })

  it('asks before leaving, and on reload', async () => {
    const { actor, router } = await seal()
    void router.navigate('/')
    const dialog = await screen.findByRole('dialog', { name: 'Leave without saving?' })
    await actor.click(within(dialog).getByRole('button', { name: 'Stay here' }))
    expect(screen.getByText(LINK)).toBeVisible()
    expect(window.dispatchEvent(new Event('beforeunload', { cancelable: true }))).toBe(false)

    void router.navigate('/')
    await actor.click(await screen.findByRole('button', { name: 'Leave anyway' }))
    expect(await screen.findByText('dashboard')).toBeVisible()
  })
})
