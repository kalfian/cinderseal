import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { mkdtemp, readdir, rm } from 'node:fs/promises'
import { createServer, type AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test as base, expect, type Browser, type Page } from '@playwright/test'

export { expect }

export const PASSWORD = 'correct horse battery'

export interface Server {
  url: string
  setupToken: string
  /** Everything the server has logged. */
  log: () => string
  /** Names of the ciphertext files on disk. */
  blobs: () => Promise<string[]>
}

async function freePort(): Promise<number> {
  const probe = createServer().listen(0, '127.0.0.1')
  await once(probe, 'listening')
  const { port } = probe.address() as AddressInfo
  probe.close()
  await once(probe, 'close')
  return port
}

/** Every test gets its own server and data directory. */
export const test = base.extend<{ server: Server; admin: Page }>({
  // Playwright requires the destructuring pattern.
  // eslint-disable-next-line no-empty-pattern
  server: async ({}, use) => {
    const data = await mkdtemp(join(tmpdir(), 'cinderseal-data-'))
    const port = await freePort()
    const url = `http://localhost:${port}`
    const child = spawn(process.env.CINDERSEAL_E2E_BINARY!, ['serve'], {
      env: { CINDERSEAL_ADDR: `127.0.0.1:${port}`, CINDERSEAL_BASE_URL: url, CINDERSEAL_DATA_DIR: data },
      stdio: ['ignore', 'pipe', 'pipe'],
    })
    let log = ''
    child.stdout.on('data', (chunk) => (log += chunk))
    child.stderr.on('data', (chunk) => (log += chunk))
    try {
      await expect.poll(() => log, { timeout: 15_000 }).toMatch(/listening/)
      await expect.poll(() => log).toMatch(/setupToken=\S+/)
      await use({
        url,
        setupToken: /setupToken=(\S+)/.exec(log)![1]!,
        log: () => log,
        blobs: () => readdir(join(data, 'blobs')),
      })
    } finally {
      if (child.exitCode === null) {
        child.kill('SIGTERM')
        await once(child, 'exit')
      }
      await rm(data, { recursive: true, force: true })
    }
  },

  /** A page signed in as the first administrator, "ada". */
  admin: async ({ page, server }, use) => {
    const problems = watch(page)
    await page.goto(server.url)
    await page.getByLabel('Setup token').fill(server.setupToken)
    await page.getByLabel('Username').fill('ada')
    await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
    await page.getByLabel('Repeat the password').fill(PASSWORD)
    await page.getByRole('button', { name: 'Create administrator' }).click()
    await expect(page.getByRole('heading', { name: 'Your seals' })).toBeVisible()
    await use(page)
    expect(problems).toEqual([])
  },
})

/** Collects uncaught errors and content security policy violations. */
export function watch(page: Page): string[] {
  const problems: string[] = []
  page.on('pageerror', (error) => problems.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error' && /Content.Security.Policy/i.test(message.text())) problems.push(message.text())
  })
  return problems
}

export interface Sealed {
  link: string
  password: string
  /** Holds the password too. Only for seals with one view. */
  oneLink?: string
}

export interface SealOptions {
  text?: string
  files?: { name: string; mimeType: string; buffer: Buffer }[]
  label?: string
  isPublic?: boolean
  once?: boolean
  password?: string
}

export async function seal(page: Page, server: Server, options: SealOptions): Promise<Sealed> {
  await page.goto(`${server.url}/new`)
  if (options.text) await page.getByLabel('Text', { exact: true }).fill(options.text)
  if (options.files) await page.locator('input[type=file]').setInputFiles(options.files)
  if (options.label) await page.getByLabel(/^Label/).fill(options.label)
  if (options.isPublic) await page.getByRole('radio', { name: /Anyone with the link and password/ }).check({ force: true })
  if (options.once) await page.getByRole('radio', { name: '1 view' }).check({ force: true })
  if (options.password) {
    await page.getByRole('radio', { name: 'Choose my own' }).check({ force: true })
    await page.getByLabel('Password', { exact: true }).fill(options.password)
  }
  await page.getByRole('button', { name: 'Seal it' }).click()
  await expect(page.getByRole('heading', { name: 'Sealed' })).toBeVisible()
  let oneLink: string | undefined
  if (options.once) {
    oneLink = (await page.getByText(/\/s\/[\w-]+#[\w-]{43}\.\S+$/).innerText()).trim()
    await page.getByText('Send link and password separately instead').click()
  }
  const link = await page.getByText(/\/s\/[\w-]+#[\w-]{43}$/).innerText()
  const password = options.password ?? (await page.getByText(/^[a-z2-9]{4}(-[a-z2-9]{4}){5}$/).innerText())
  await page.getByRole('checkbox', { name: /^I have saved the link/ }).check({ force: true })
  await page.getByRole('button', { name: 'Done' }).click()
  await expect(page.getByRole('heading', { name: 'Your seals' })).toBeVisible()
  return { link: link.trim(), password: password.trim(), oneLink }
}

/** A separate visitor without any session. */
export async function visitor(browser: Browser): Promise<Page> {
  return (await browser.newContext({ locale: 'en-US' })).newPage()
}

export async function breakSeal(page: Page, { link, password }: Sealed) {
  await page.goto(link)
  await page.getByLabel('Seal password').fill(password)
  await page.getByRole('button', { name: 'Break the seal' }).click()
}

export async function logIn(page: Page, username: string, password: string) {
  await page.getByLabel('Username').fill(username)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Log in' }).click()
}
