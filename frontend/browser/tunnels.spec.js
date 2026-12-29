import { readFileSync } from 'node:fs'
import { action, dialog, expect, put, row, save, test, toast } from './console.js'

test.describe.configure({ mode: 'serial' })

test('a tunnel is made, gets its key, and another one', async ({ page }) => {
  await page.goto('/site-to-site/ipsec')
  await page.getByRole('button', { name: 'New connection' }).click()
  await dialog(page).getByLabel('Name', { exact: true }).fill('Branch')
  await put(page, 'Local interface', 'LAN')
  await put(page, 'Local networks', 'LAN (Network)')
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page).locator('[aria-invalid="true"]').first()).toBeVisible() // no remote network yet
  await put(page, 'Remote networks', 'Cameras (Network)')
  await dialog(page).getByLabel('Remote identity').fill('branch.example.com')
  await dialog(page).getByLabel('Gateway type').selectOption('Respond only') // the other end has no address here
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page).getByRole('heading', { name: 'Preshared key of Branch' })).toBeVisible() // asked for at once
  await dialog(page).getByRole('button', { name: 'Cancel', exact: true }).click()

  const line = row(page, 'Branch')
  await expect(line).toContainText('Waits for the file or key')
  const typed = []
  for (const key of ['first-invented-key-of-a-test', 'second-invented-key-of-a-test']) {
    await action(page, line, 'Set the key')
    await expect(dialog(page).getByLabel('Key', { exact: true })).toHaveValue('') // nothing shows the one in use
    await dialog(page).getByLabel('Key', { exact: true }).fill(key)
    await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
    await toast(page, 'The key of Branch was changed')
    await expect(dialog(page)).toHaveCount(0)
    await expect(line).not.toContainText('Waits for the file or key')
    typed.push(key)
  }
  const said = await page.evaluate(async () => (await (await fetch('/api/config')).text()) + (await (await fetch('/api/sites')).text()))
  for (const key of typed) expect(said).not.toContain(key)
})

test('every state of a tunnel says what it means', async ({ page }) => {
  let now = {}
  await page.route('**/api/sites', async (route) => {
    const list = await (await route.fetch()).json()
    await route.fulfill({ json: list.map((s) => ({ id: s.id, ...now })) })
  })
  const up = { peer: '198.51.100.7', since: '2026-01-02T03:04:05Z', received: 2048, sent: 4096 }
  for (const [state, ...texts] of [
    [{ state: 'up', ...up }, 'Up', '198.51.100.7'],
    [{ state: 'partial', ...up, missing: ['10.0.0.0/24 = 10.9.0.0/24'] }, 'Partly up', 'Not up: 10.0.0.0/24 = 10.9.0.0/24'],
    [{ state: 'down', problem: 'the other end does not answer' }, 'Down', 'the other end does not answer'],
    [{ state: 'missing' }, 'Waits for the file or key'],
    [{ state: 'off' }, 'Off'],
  ]) {
    now = state
    await page.goto('/site-to-site/ipsec')
    for (const text of texts) await expect(row(page, 'Branch')).toContainText(text)
  }
})

test('two ends with certificates: each gives its own and gets that of the other', async ({ page }) => {
  await page.goto('/site-to-site/ipsec')
  await action(page, row(page, 'Branch'), 'Edit')
  await dialog(page).getByLabel('Authentication').selectOption('Certificate')
  await save(page)
  const line = row(page, 'Branch')
  await expect(line).toContainText('Waits for the file or key')
  await line.getByRole('button', { name: /^Actions of/ }).click()
  await expect(page.getByRole('menuitem', { name: 'Set the key' })).toHaveCount(0)
  const [file] = await Promise.all([page.waitForEvent('download'), page.getByRole('menuitem', { name: 'Certificate of this end' }).click()])
  expect(file.suggestedFilename()).toBe('Branch.crt')
  const text = readFileSync(await file.path(), 'utf8')
  expect(text).toMatch(/^-----BEGIN CERTIFICATE-----/)
  expect(text).not.toContain('PRIVATE KEY')

  await action(page, line, 'Edit')
  await dialog(page).getByLabel('Certificate of the other end').fill('not a certificate')
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page).getByText('this is not the certificate of the other end')).toBeVisible()
  await dialog(page).getByLabel('Certificate of the other end').fill(text) // any one will do here
  await save(page)
  await expect(line).not.toContainText('Waits for the file or key')
})

test('a tunnel of WireGuard shows its key, waits for the other, and refuses its own', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.goto('/site-to-site/wireguard')
  await page.getByRole('button', { name: 'New connection' }).click()
  await dialog(page).getByLabel('Name', { exact: true }).fill('Works')
  await put(page, 'Local networks', 'LAN (Network)')
  await put(page, 'Remote networks', 'Cameras (Network)')
  await expect(dialog(page).getByLabel('Port', { exact: true })).toHaveCount(0) // only with an address to listen on
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page).getByText('a gateway to connect to or an address to listen on is needed')).toBeVisible()
  await put(page, 'Listen on', 'LAN (Address)')
  await expect(dialog(page).getByLabel('Port', { exact: true })).toHaveValue('51821')
  await save(page)

  const line = row(page, 'Works')
  await expect(line).toContainText('Waits for the file or key')
  await expect(line).toContainText('UDP 51821')
  await line.getByRole('button', { name: 'Copy the public key' }).click()
  await toast(page, 'The public key was copied')
  const own = await page.evaluate(() => navigator.clipboard.readText())
  expect(own).toMatch(/^[A-Za-z0-9+/]{43}=$/)
  await expect(line).toContainText(own)

  await action(page, line, 'Edit')
  await dialog(page).getByLabel('Public key of the other end').fill(own)
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page).getByText('this is the key of this firewall')).toBeVisible()
  await dialog(page).getByLabel('Public key of the other end').fill('xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=')
  await save(page)
  await expect(line).not.toContainText('Waits for the file or key')
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/wg-list.png` })

  await page.route('**/api/sites', async (route) => {
    const list = await (await route.fetch()).json()
    await route.fulfill({
      json: list.map((s) => ({
        ...s,
        state: 'up',
        peer: '198.51.100.7:51821',
        since: '2026-01-02T03:04:05Z',
        received: 2048,
        sent: 4096,
        problem: '',
      })),
    })
  })
  await page.goto('/site-to-site/wireguard')
  await expect(line).toContainText('198.51.100.7:51821, last handshake')
  if (process.env.SHOTS) {
    await page.screenshot({ path: `${process.env.SHOTS}/wg-up.png` })
    await action(page, line, 'Edit')
    await page.waitForTimeout(400)
    await page.screenshot({ path: `${process.env.SHOTS}/wg-form.png` })
  }
})
