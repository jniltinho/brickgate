import { expect, test } from './console.js'

// The pictures of the README, from the invented configuration of internal/sample: make screenshots
test.skip(!process.env.SCREENS, 'only for make screenshots')

test('updates', async ({ page }) => {
  await page.goto('/management/updates')
  await page.getByRole('button', { name: 'Install all' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Install', exact: true }).click()
  await page.getByRole('button', { name: 'Show the output' }).click()
  await expect(page.getByRole('log')).toContainText('Setting up openssl')
  await page.screenshot({ path: `${process.env.SCREENS}/updates.png`, animations: 'disabled' })
})
test.use({ viewport: { width: 1600, height: 900 }, deviceScaleFactor: 1.5 }) // sharp on a screen of 4K

for (const [name, path, theme] of [
  ['dashboard', '/', 'classic'],
  ['rules', '/protection/firewall/rules', 'classic'],
  ['nat', '/protection/nat/rules', 'admanager'],
  ['live-log', '/logs/firewall/live', 'graphite'],
  ['definitions', '/definitions/networks', 'navy-dark'],
]) {
  test(name, async ({ page }) => {
    await page.addInitScript((t) => localStorage.setItem('brickgate.theme', t), theme)
    // the dashboard shows this computer and even steps: here they are a small firewall and a day at work
    await page.route('**/api/status', async (route) => {
      const x = await (await route.fetch()).json()
      const rate = { lan0: [18e6, 241e6], wan0: [246e6, 21e6] }
      x.links = x.links.map((l) => ({ ...l, in: rate[l.name]?.[0] || 0, out: rate[l.name]?.[1] || 0 }))
      await route.fulfill({
        json: {
          ...x,
          system: 'Debian GNU/Linux 13 (trixie)',
          uptime: 1.9e6,
          cpu: 14,
          memory: [1.3 * 2 ** 30, 4 * 2 ** 30],
          disk: [3.1 * 2 ** 30, 32 * 2 ** 30],
          clients: 9,
          warnings: [],
        },
      })
    })
    await page.route('**/api/charts/*', async (route) => {
      const x = await (await route.fetch()).json()
      x.points = x.points.map((p, i) => {
        const w = 1 + 0.35 * Math.sin(i / 7) + 0.2 * Math.sin(i / 2.3) + 0.1 * Math.sin(i * 1.7)
        return {
          ...p,
          cpu: 12 * w,
          memory: 32 + w,
          allowed: 5200 * w,
          blocked: 420 + 150 * Math.sin(i / 3),
          clients: 7 + Math.round(2 * Math.sin(i / 9)),
          traffic: { wan0: [210e6 * w, 24e6 * w], lan0: [24e6 * w, 210e6 * w] },
        }
      })
      await route.fulfill({ json: x })
    })
    await page.goto(path)
    await expect(page.locator('main')).toBeVisible()
    await page.waitForTimeout(4000) // the charts and the log fill
    await page.screenshot({ path: `${process.env.SCREENS}/${name}.png`, animations: 'disabled' })
  })
}
