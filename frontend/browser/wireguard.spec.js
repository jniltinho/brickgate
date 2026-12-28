import { readFileSync } from 'node:fs'
import { action, dialog, expect, keep, put, row, save, test, toast } from './console.js'

test('a device is added, gets another file and is deleted', async ({ page }) => {
  await page.goto('/remote-access/wireguard-settings')
  await page.getByLabel('Server on').check()
  await page.getByLabel('Public address').fill('vpn.example.com')
  await page.getByLabel('Listen on').fill('Internet (Address)')
  await page.getByLabel('Listen on').press('Enter')
  await page.getByRole('button', { name: 'Apply', exact: true }).click()
  await keep(page)
  await expect(page.getByText('The VPN server is running')).toBeVisible()

  await page.goto('/remote-access/profiles')
  await page.getByRole('button', { name: 'New profile' }).click()
  await dialog(page).getByLabel('Name', { exact: true }).fill('Telephones')
  await put(page, 'Users', 'bia (VPN)')
  await put(page, 'Networks', 'LAN (Network)')
  await save(page)
  await keep(page)
  await row(page, 'Telephones').getByRole('switch').click()
  await keep(page)

  await page.goto('/remote-access/wireguard')
  await page.getByRole('button', { name: 'New device' }).click()
  await dialog(page).getByRole('button', { name: 'Make the file' }).click()
  await expect(dialog(page).locator('[aria-invalid="true"]')).toBeVisible() // no name yet
  await dialog(page).getByLabel('Name', { exact: true }).fill('Telephone of a test')
  const files = []
  const take = async () => {
    await dialog(page).getByRole('button', { name: 'Make the file' }).click()
    await expect(dialog(page).getByRole('img', { name: 'Code for the telephone' })).toBeVisible()
    const [got] = await Promise.all([page.waitForEvent('download'), dialog(page).getByRole('button', { name: 'Download' }).click()])
    expect(got.suggestedFilename()).toMatch(/^[a-z0-9-]{1,15}\.conf$/)
    files.push(readFileSync(await got.path(), 'utf8'))
    expect(files.at(-1)).toContain('Endpoint = vpn.example.com:51820')
    await dialog(page).getByRole('button', { name: 'Close', exact: true }).last().click()
    await expect(dialog(page)).toHaveCount(0)
  }
  await take()
  const line = row(page, 'Telephone of a test')
  await expect(line).toContainText('198.51.100.77:40000')
  await action(page, line, 'New file')
  await take()
  const [first, second] = files.map((f) => f.match(/PrivateKey = (.*)/)[1])
  expect(first).not.toBe(second)
  const said = await page.evaluate(async () => (await (await fetch('/api/wireguard')).text()) + (await (await fetch('/api/config')).text()))
  for (const key of [first, second]) expect(said).not.toContain(key)

  await action(page, line, 'Delete')
  await dialog(page).getByRole('button', { name: 'Delete', exact: true }).click()
  await toast(page, 'Telephone of a test was deleted')
  await expect(line).toHaveCount(0)
})

test('a device that is not heard is marked', async ({ page }) => {
  const x = { id: 1, name: 'Old telephone', username: 'bia', ipv4: '10.242.3.2', ipv6: 'fd00::2', heard_from: '', received: 0, sent: 0 }
  await page.route('**/api/wireguard', (route) =>
    route.fulfill({ json: { running: true, devices: [{ ...x, heard_at: 0, forgotten: true, closed: 'account' }] } }),
  )
  await page.goto('/remote-access/wireguard')
  for (const text of ['Never', 'Silent for more than 90 days', 'Its user is off'])
    await expect(row(page, 'Old telephone')).toContainText(text)
})
