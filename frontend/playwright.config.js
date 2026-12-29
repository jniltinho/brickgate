import { defineConfig } from '@playwright/test'

// Started by internal/browser, which serves the consoles: make test-browser
const results = process.env.RESULTS

export default defineConfig({
  testDir: 'browser',
  outputDir: results,
  workers: 1, // the tests of a part share one configuration
  forbidOnly: !!process.env.CI,
  timeout: process.env.CI ? 90_000 : 30_000, // the machines of GitHub are slow, and run several parts at once
  expect: { timeout: process.env.CI ? 15_000 : 7_000 },
  reporter: 'list',
  use: {
    baseURL: process.env.CONSOLE,
    channel: 'chrome',
    ignoreHTTPSErrors: true,
    viewport: { width: 1920, height: 1080 },
    locale: 'en-US',
    storageState: `${results}/session.json`,
    contextOptions: { reducedMotion: 'reduce' }, // a test does not act on a page that is fading away
    actionTimeout: process.env.CI ? 15_000 : 7_000,
    screenshot: 'only-on-failure',
  },
  projects:
    process.env.PART === 'guide' // in the lab: it signs in at two firewalls by itself
      ? [{ name: 'guide', testMatch: 'guide.js', use: { storageState: { cookies: [], origins: [] } } }]
      : [
          // a new machine has no account
          ...(process.env.PART === 'setup'
            ? []
            : [{ name: 'sign-in', testMatch: 'sign-in.js', use: { storageState: { cookies: [], origins: [] } } }]),
          { name: 'console', testMatch: `${process.env.PART}.spec.js`, dependencies: process.env.PART === 'setup' ? [] : ['sign-in'] },
        ],
})
