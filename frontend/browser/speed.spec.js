import { expect, row, test } from './console.js'

test('5000 definitions: the first page within a second, and search over all', async ({ browser }) => {
  const context = await browser.newContext({
    baseURL: process.env.BIG_CONSOLE,
    storageState: { cookies: [], origins: [] },
    ignoreHTTPSErrors: true,
  })
  const page = await context.newPage()
  await page.goto('/')
  await page.getByLabel('User name').fill('ana')
  await page.getByLabel('Password', { exact: true }).fill(process.env.PASSWORD)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('navigation', { name: 'Main menu' })).toBeVisible()
  await page.goto('/definitions/networks')
  await expect(page.getByText('Host 0000')).toBeVisible()
  expect(await page.evaluate(() => performance.now())).toBeLessThan(1000)
  await page.getByLabel('Find').fill('Host 4999')
  await expect(row(page, 'Host 4999')).toHaveCount(1, { timeout: 500 })
  await context.close()
})
