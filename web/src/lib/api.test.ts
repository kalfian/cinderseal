import { afterEach, describe, expect, it, vi } from 'vitest'
import { createTranslator } from '../i18n'
import { api, ApiError, setSessionErrorHandler } from './api'
import { errorText } from './errors'

const en = createTranslator('en')

function answer(status: number, body: unknown, headers: Record<string, string> = {}) {
  const text = typeof body === 'string' ? body : JSON.stringify(body)
  return vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(status === 204 ? null : text, { status, headers }))
}
const failure = (promise: Promise<unknown>) => promise.then(() => undefined, (error: unknown) => error as ApiError)

afterEach(() => setSessionErrorHandler(() => {}))

describe('api', () => {
  it('sends JSON and reads the answer', async () => {
    const fetch = answer(200, { access: 'public' })
    await expect(api.openInfo('a/b', 'proof')).resolves.toEqual({ access: 'public' })
    const [path, init] = fetch.mock.calls[0]!
    expect(path).toBe('/api/open/a%2Fb/info')
    expect(init).toMatchObject({ method: 'POST', body: '{"linkProof":"proof"}', cache: 'no-store' })
  })

  it('accepts an empty 204', async () => {
    answer(204, '')
    await expect(api.logout()).resolves.toBeUndefined()
  })

  it('keeps the details of an error', async () => {
    answer(403, { error: { code: 'wrong_password', message: 'x', attemptsRemaining: 3 } })
    const error = await failure(api.unlock('s', { linkProof: 'p', openToken: 'o', ticket: 't' }))
    expect(error).toMatchObject({ code: 'wrong_password', status: 403, fields: { attemptsRemaining: 3 } })
  })

  it('reads Retry-After on 429, also when a proxy answers', async () => {
    answer(429, '<html>', { 'Retry-After': '90' })
    const error = await failure(api.seals())
    expect(errorText(error, en)).toBe('Too many attempts. Try again in 1 minute, 30 seconds.')
  })

  it('turns a failed connection into a network error', async () => {
    vi.spyOn(globalThis, 'fetch').mockRejectedValue(new TypeError('Failed to fetch https://secret'))
    expect(await failure(api.seals())).toMatchObject({ code: 'network', message: 'network' })
  })

  it('reports an ended session and a required password change, but not a failed login', async () => {
    const handler = vi.fn()
    setSessionErrorHandler(handler)
    answer(401, { error: { code: 'unauthorized' } })
    await failure(api.seals())
    answer(403, { error: { code: 'password_change_required' } })
    await failure(api.seals())
    answer(401, { error: { code: 'invalid_credentials' } })
    await failure(api.login({ username: 'a', password: 'b' }))
    answer(401, { error: { code: 'unauthorized' } })
    await failure(api.changePassword({ currentPassword: 'a', newPassword: 'b' }, true))
    expect(handler.mock.calls).toEqual([['unauthorized'], ['password_change_required']])
  })
})

it('pages through the admin lists', async () => {
  const fetch = answer(200, { seals: [], next: null })
  await api.admin.seals('burned', 'a b')
  answer(200, { entries: [], next: null })
  await api.admin.audit()
  expect(fetch.mock.calls.map((call) => call[0])).toEqual([
    '/api/admin/seals?status=burned&before=a+b',
    '/api/admin/audit?',
  ])
})

describe('errorText', () => {
  it('translates by code in both languages', () => {
    const error = new ApiError('last_admin', 409)
    expect(errorText(error, en)).toMatch(/last active administrator/)
    expect(errorText(error, createTranslator('id'))).toMatch(/administrator aktif terakhir/)
  })
  it('names the rejected field', () => {
    expect(errorText(new ApiError('validation', 422, { field: 'username' }), en)).toMatch(/3 to 32/)
    expect(errorText(new ApiError('validation', 422, { field: 'constructor' }), en)).toMatch(/not accepted/)
  })
  it('never shows raw text for unknown failures', () => {
    expect(errorText(new Error('key abc'), en)).toBe(en.t('error.unknown'))
    expect(errorText(new ApiError('brand_new', 418), en)).toBe(en.t('error.unknown'))
  })
})
