import { expect, PASSWORD, seal, test } from './fixtures'

test('an API token works within its scopes until it is revoked', async ({ admin, playwright, server }) => {
  await seal(admin, server, { text: 'x', label: 'from the browser' })
  await admin.goto(`${server.url}/account/api`)
  await admin.getByRole('button', { name: 'Create token' }).click()
  const dialog = admin.getByRole('dialog')
  await dialog.getByLabel('Name', { exact: true }).fill('ci bot')
  await dialog.getByRole('checkbox', { name: /Create and manage seals/ }).uncheck({ force: true })
  await dialog.getByLabel('Your account password').fill(PASSWORD)
  await dialog.getByRole('button', { name: 'Create token' }).click()
  const token = (await admin.getByText(/^cs_[\w-]{43}$/).innerText()).trim()
  await admin.getByRole('checkbox', { name: 'I have saved the token' }).check({ force: true })
  await admin.getByRole('button', { name: 'Done' }).click()
  await expect(admin.getByRole('heading', { name: 'ci bot' })).toBeVisible()

  const api = await playwright.request.newContext({
    baseURL: server.url,
    extraHTTPHeaders: { Authorization: `Bearer ${token}` },
  })
  const list = await api.get('/api/seals')
  expect((await list.json()).seals).toMatchObject([{ label: 'from the browser' }])
  expect((await api.post('/api/seals')).status()).toBe(403)
  expect((await api.get('/api/admin/users')).status()).toBe(403)
  expect((await api.get('/api/tokens')).status()).toBe(403)

  await admin.getByRole('button', { name: 'Revoke ci bot' }).click()
  await admin.getByRole('dialog').getByRole('button', { name: 'Revoke token' }).click()
  await expect(admin.getByRole('heading', { name: 'ci bot' })).toHaveCount(0)
  expect((await api.get('/api/seals')).status()).toBe(401)
  expect(server.log()).not.toContain(token)
  await api.dispose()
})
