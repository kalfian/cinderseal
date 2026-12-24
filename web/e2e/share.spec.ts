import { execFileSync } from 'node:child_process'
import { writeFileSync } from 'node:fs'
import { readFile } from 'node:fs/promises'
import { breakSeal, expect, logIn, PASSWORD, seal, test, visitor, watch } from './fixtures'

test('a public seal opens with link and password, and secrets never reach the server', async ({ admin, browser, server }) => {
  const message = 'meet at the harbour, värde 🔥'
  const requests: string[] = []
  const guest = await visitor(browser)
  const problems = watch(guest)
  for (const page of [admin, guest]) {
    page.on('request', (r) =>
      requests.push([r.url(), JSON.stringify(r.headers()), r.postDataBuffer()?.toString('latin1') ?? ''].join('\n')),
    )
  }
  const sealed = await seal(admin, server, { text: message, isPublic: true })
  await breakSeal(guest, sealed)
  await expect(guest.getByRole('heading', { name: 'Seal opened' })).toBeVisible()
  await expect(guest.getByText(message)).toBeVisible()

  const linkKey = sealed.link.split('#')[1]!
  expect(requests.length).toBeGreaterThan(5)
  for (const value of [linkKey, sealed.password, 'harbour']) {
    expect(requests.filter((request) => request.includes(value))).toEqual([])
    expect(server.log()).not.toContain(value)
  }
  const stored = await guest.evaluate(() => JSON.stringify([{ ...localStorage }, { ...sessionStorage }, history.state]))
  expect(stored).not.toContain(linkKey)
  expect(stored).not.toContain(sealed.password)
  expect(problems).toEqual([])
})

test('files arrive intact and keep their names', async ({ admin, browser, browserName, server }) => {
  const big = Buffer.alloc(3_000_000, 7)
  const html = Buffer.from('<script>alert(1)</script>')
  const sealed = await seal(admin, server, {
    files: [
      { name: 'laporan akhir.bin', mimeType: 'application/octet-stream', buffer: big },
      { name: 'page.html', mimeType: 'text/html', buffer: html },
    ],
    isPublic: true,
  })
  const guest = await visitor(browser)
  await breakSeal(guest, sealed)
  for (const [name, content] of [['laporan akhir.bin', big], ['page.html', html]] as const) {
    const pending = guest.waitForEvent('download')
    await guest.getByRole('button', { name: `Download ${name}` }).click()
    const download = await pending
    // The Linux build of WebKit replaces spaces in download names.
    expect(download.suggestedFilename()).toBe(browserName === 'webkit' ? name.replaceAll(' ', '_') : name)
    expect((await readFile(await download.path())).equals(content)).toBe(true)
  }
})

test('a single-view seal burns after one opening, and looking at it does not count', async ({ admin, browser, server }) => {
  const sealed = await seal(admin, server, { text: 'only once', isPublic: true, once: true, label: 'one shot' })
  const preview = await visitor(browser)
  await preview.goto(sealed.link)
  await expect(preview.getByRole('button', { name: 'Break the seal' })).toBeVisible()

  const first = await visitor(browser)
  await breakSeal(first, sealed)
  await expect(first.getByText('only once')).toBeVisible()

  const second = await visitor(browser)
  await second.goto(sealed.link)
  await expect(second.getByRole('heading', { name: 'This seal cannot be opened' })).toBeVisible()

  // Neither can the next person at the same browser.
  await first.reload()
  await expect(first.getByRole('heading', { name: 'This seal cannot be opened' })).toBeVisible()

  await admin.goto(server.url)
  await expect(admin.getByText('All views used')).toBeVisible()
})

test('the password never reaches the server, and a link never holds it', async ({ admin, browser, server }) => {
  const sealed = await seal(admin, server, { text: 'by link and password', isPublic: true, once: true })
  expect(sealed.link).not.toContain(sealed.password)
  const reader = await visitor(browser)
  const sent: string[] = []
  reader.on('request', (request) => sent.push(request.url() + (request.postData() ?? '')))
  await reader.goto(`${sealed.link}.${sealed.password}`)
  await expect(reader.getByRole('heading', { name: 'The link is incomplete' })).toBeVisible()
  await breakSeal(reader, sealed)
  await expect(reader.getByText('by link and password')).toBeVisible()
  expect(sent.join()).not.toContain(sealed.password)
  expect(await reader.evaluate(() => sessionStorage.length)).toBe(0)
  expect(server.log()).not.toContain(sealed.password)
})

test('a seal made in a terminal opens in the browser', async ({ admin, browser, server }) => {
  const secret = await admin.evaluate(async (currentPassword) => {
    const response = await fetch('/api/tokens', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: 'terminal', scopes: ['seals:write'], expiresInDays: 1, currentPassword }),
    })
    return ((await response.json()) as { secret: string }).secret
  }, PASSWORD)
  const passwordFile = test.info().outputPath('personal')
  writeFileSync(passwordFile, 'several plain words\n', { mode: 0o600 })
  const out = execFileSync(process.env.CINDERSEAL_E2E_BINARY!, ['seal', '--public', '--json'], {
    env: { CINDERSEAL_URL: server.url, CINDERSEAL_TOKEN: secret, CINDERSEAL_PASSWORD_FILE: passwordFile },
    input: 'from a terminal\n',
    encoding: 'utf8',
  })
  expect(out).not.toContain('from a terminal')
  const personal = 'several plain words'
  expect(out).not.toContain(personal)
  const reader = await visitor(browser)
  await breakSeal(reader, { link: (JSON.parse(out) as { link: string }).link, password: personal })
  await expect(reader.getByText('from a terminal')).toBeVisible()
})

test('a login-only seal asks for an account and keeps the link', async ({ admin, browser, server }) => {
  const sealed = await seal(admin, server, { text: 'members only' })
  const guest = await visitor(browser)
  await guest.goto(sealed.link)
  await logIn(guest, 'ada', PASSWORD)
  await guest.getByLabel('Seal password').fill(sealed.password)
  await guest.getByRole('button', { name: 'Break the seal' }).click()
  await expect(guest.getByText('members only')).toBeVisible()
})

test('ten wrong passwords lock the seal', async ({ admin, browser, server }) => {
  const sealed = await seal(admin, server, { text: 'guarded', isPublic: true, password: 'my own password' })
  const guest = await visitor(browser)
  await guest.goto(sealed.link)
  for (let left = 9; left >= 0; left--) {
    await guest.getByLabel('Seal password').fill(`wrong password ${left}`)
    await guest.getByRole('button', { name: 'Break the seal' }).click()
    if (left > 0) await expect(guest.getByRole('alert')).toContainText(new RegExp(`Wrong password\\. ${left} attempts? left`))
  }
  await expect(guest.getByRole('heading', { name: 'Locked for a moment' })).toBeVisible()
})

test('losing the answer to the last unlock does not lose the seal', async ({ admin, browser, server }) => {
  const sealed = await seal(admin, server, { text: 'still here', isPublic: true, once: true })
  const guest = await visitor(browser)
  let lost = 0
  await guest.route('**/unlock', async (route) => {
    if (lost > 0) return route.continue()
    lost++
    await route.fetch() // the server counts the view, but the browser never hears of it
    await route.abort('connectionreset')
  })
  await breakSeal(guest, sealed)
  await expect(guest.getByText('still here')).toBeVisible({ timeout: 20_000 })
  expect(lost).toBe(1)
})
