import AxeBuilder from '@axe-core/playwright'
import { expect, logIn, PASSWORD, seal, test, visitor } from './fixtures'

test('burning a seal removes its ciphertext from the disk', async ({ admin, browser, server }) => {
  const sealed = await seal(admin, server, { text: 'burn me', isPublic: true, label: 'to burn' })
  expect(await server.blobs()).toHaveLength(1)
  await admin.getByRole('link', { name: /to burn/ }).click()
  await admin.getByRole('button', { name: 'Burn now' }).click()
  await admin.getByRole('button', { name: 'Burn it' }).click()
  await expect(admin.getByText('Burned by you').first()).toBeVisible()
  await expect.poll(server.blobs).toEqual([])
  const guest = await visitor(browser)
  await guest.goto(sealed.link)
  await expect(guest.getByRole('heading', { name: 'This seal cannot be opened' })).toBeVisible()
})

test('a new user must replace the temporary password, and a reroll ends the session', async ({ admin, browser, server }) => {
  await admin.goto(`${server.url}/admin/users`)
  await admin.getByRole('button', { name: 'Add user' }).click()
  const dialog = admin.getByRole('dialog')
  await dialog.getByLabel('Username').fill('budi')
  await dialog.getByRole('button', { name: 'Create user' }).click()
  const temporary = (await admin.getByRole('dialog').locator('output, code, [data-secret]').first().innerText()).trim()

  const user = await visitor(browser)
  await user.goto(server.url)
  await logIn(user, 'budi', temporary)
  await expect(user.getByRole('heading', { name: 'Choose your own password' })).toBeVisible()
  await user.goto(`${server.url}/new`)
  await expect(user.getByRole('heading', { name: 'Choose your own password' })).toBeVisible()
  await user.getByLabel('Temporary password', { exact: true }).fill(temporary)
  await user.getByLabel('New password', { exact: true }).fill(PASSWORD)
  await user.getByLabel('Repeat the password').fill(PASSWORD)
  await user.getByRole('button', { name: 'Change password' }).click()
  await expect(user.getByRole('heading', { name: 'Choose your own password' })).toHaveCount(0)
  await user.goto(server.url)
  await expect(user.getByRole('heading', { name: 'Your seals' })).toBeVisible()
  await expect(user.getByRole('link', { name: 'Admin' })).toHaveCount(0)

  await admin.goto(`${server.url}/admin/users`)
  await admin.getByRole('button', { name: 'Manage budi' }).click()
  await admin.getByRole('dialog').getByRole('button', { name: 'New temporary password' }).click()
  await admin.getByRole('dialog', { name: /Replace the password of budi/ }).getByRole('button', { name: 'Replace password' }).click()
  await expect(admin.getByRole('dialog', { name: /Temporary password for budi/ })).toBeVisible()
  await user.reload()
  await expect(user.getByRole('button', { name: 'Log in' })).toBeVisible()
})

test('administrators see metadata but no labels', async ({ admin, server }) => {
  await seal(admin, server, { text: 'x', label: 'private label' })
  await admin.goto(`${server.url}/admin/seals`)
  await expect(admin.getByRole('button', { name: /^Burn seal/ })).toBeVisible()
  await expect(admin.getByText('private label')).toHaveCount(0)
})

test('registration follows the setting', async ({ admin, browser, server }) => {
  const guest = await visitor(browser)
  await guest.goto(`${server.url}/register`)
  await expect(guest.getByText('Registration is closed on this server.', { exact: false })).toBeVisible()
  await admin.goto(`${server.url}/admin/settings`)
  await admin.getByLabel('Open registration').check({ force: true })
  await admin.getByRole('button', { name: 'Save changes' }).click()
  await expect(admin.getByText('Settings saved.')).toBeVisible()
  await guest.goto(`${server.url}/register`)
  await guest.getByLabel('Username').fill('citra')
  await guest.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await guest.getByLabel('Repeat the password').fill(PASSWORD)
  await guest.getByRole('button', { name: 'Create account' }).click()
  await expect(guest.getByRole('heading', { name: 'Your seals' })).toBeVisible()
})

test('main pages have no detectable accessibility problems', async ({ admin, server }) => {
  await seal(admin, server, { text: 'x', label: 'for axe' })
  for (const path of ['/', '/new', '/admin/users', '/admin/seals', '/admin/settings', '/admin/audit']) {
    await admin.goto(server.url + path)
    await expect(admin.getByRole('heading', { level: 1 })).toBeVisible()
    expect((await new AxeBuilder({ page: admin }).analyze()).violations, path).toEqual([])
  }
})
