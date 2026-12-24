import { defineConfig, devices } from '@playwright/test'

// Runs against the real server binary with the embedded web build: run `npm run build` first.
export default defineConfig({
  testDir: 'e2e',
  globalSetup: './e2e/build-server.ts',
  fullyParallel: true,
  workers: process.env.CI ? 2 : 4,
  forbidOnly: !!process.env.CI,
  timeout: 45_000,
  expect: { timeout: 10_000 },
  reporter: [['list']],
  // Traces would record links and passwords, but only of throwaway test servers.
  use: { trace: 'retain-on-failure', locale: 'en-US' },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
    { name: 'mobile', use: { ...devices['Pixel 7'] }, testMatch: /share\.spec/ },
    // `npx playwright install firefox webkit` first; CI runs them.
    ...(process.env.CI || process.env.ALL_BROWSERS
      ? [
          { name: 'firefox', use: { ...devices['Desktop Firefox'] }, testMatch: /share\.spec/ },
          // On CI, WebKit once hung while loading a page. Not reproduced in 24 repeats; a retry is reported as flaky.
          { name: 'webkit', use: { ...devices['Desktop Safari'] }, testMatch: /share\.spec/, retries: process.env.CI ? 1 : 0 },
        ]
      : []),
  ],
})
