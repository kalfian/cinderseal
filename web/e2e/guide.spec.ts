import { expect, test } from './fixtures'

test('agents can read the setup instructions without an account or JavaScript', async ({ request, server }) => {
  for (const path of ['/llms.txt', '/mcp']) {
    const response = await request.get(server.url + path)
    expect(response.status()).toBe(200)
    expect(response.headers()['content-type']).toContain('text/plain')
    const text = await response.text()
    expect(text).toContain(`${server.url}/mcp`)
    expect(text).toContain('claude mcp add')
    expect(text).not.toContain(server.setupToken)
  }
})

test('people can read the guide without an account', async ({ page, server }) => {
  await page.goto(`${server.url}/integrations`)
  await expect(page.getByRole('heading', { level: 1, name: 'Integrations' })).toBeVisible()
  await expect(page.getByLabel('Paste this prompt into your AI agent')).toHaveValue(new RegExp(`${server.url}/llms.txt`))
})
