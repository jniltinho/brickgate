import { action, dialog, expect, put, row, save, test, unfold } from './console.js'

const label = 'New connections per minute from each source'
const limit = (page) => dialog(page).getByLabel(label, { exact: true })
const shown = 'At most 10 new connections per minute from each source'

test('a rule gets a limit, which is refused, shown and gone with the action', async ({ page }) => {
  await page.goto('/protection/firewall/rules')
  await page.getByRole('button', { name: 'New rule…' }).click()
  await put(page, 'Sources', 'Partner network 01')
  await put(page, 'Services', 'HTTPS')
  await put(page, 'Destinations', 'Internet')
  await dialog(page).getByLabel('Comment').fill('with a limit')
  await unfold(page)
  await expect(dialog(page)).toContainText('What a limit drops is logged also when this is off')
  await limit(page).fill('10001')
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page)).toContainText('1 to 10000 connections per minute')
  await limit(page).fill('10')
  await save(page)
  await page.getByLabel('Find').fill('with a limit')
  const line = row(page, 'with a limit')
  await expect(line).toContainText(shown)

  // an empty field takes it away, and another action hides it
  await action(page, line, 'Edit')
  await limit(page).fill('')
  await save(page)
  await expect(line).not.toContainText(shown)
  await action(page, line, 'Edit')
  if (!(await limit(page).isVisible())) await unfold(page)
  await limit(page).fill('10')
  await dialog(page).getByLabel('Action').selectOption('Drop')
  await expect(limit(page)).toHaveCount(0)
  await save(page)
  await expect(line).not.toContainText(shown)
  await action(page, line, 'Delete')
  await dialog(page).getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(line).toHaveCount(0)
})

test('a published server has a limit only with its automatic rule', async ({ page }) => {
  await page.goto('/protection/nat/rules')
  await page.getByRole('button', { name: 'New NAT rule…' }).click()
  await put(page, 'For traffic from', 'Any')
  await put(page, 'Using service', 'HTTPS')
  await put(page, 'Going to', 'Internet (Address)')
  await put(page, 'Change the destination to', 'Servers host 000')
  await dialog(page).getByLabel('Comment').fill('published with a limit')
  await unfold(page)
  await expect(limit(page)).toHaveCount(0)
  await dialog(page).getByLabel('Automatic firewall rule').check()
  await limit(page).fill('10')
  await save(page)
  await page.getByLabel('Find').fill('published with a limit')
  const line = row(page, 'published with a limit')
  await expect(line).toContainText(shown)
  await action(page, line, 'Edit')
  await dialog(page).getByLabel('Automatic firewall rule').uncheck()
  await expect(limit(page)).toHaveCount(0)
  await save(page)
  await expect(line).not.toContainText(shown)
  await action(page, line, 'Delete')
  await dialog(page).getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(line).toHaveCount(0)
})

test('what a limit dropped leads to its rule and to its translation', async ({ page }) => {
  await page.goto('/logs/firewall/search')
  const objects = await page.evaluate(async () => (await (await fetch('/api/config')).json()).objects)
  const [rule, nat] = ['rule', 'nat'].map((kind) => objects.find((o) => o.kind === kind).id)
  const entry = (id) => ({
    at: Date.now(),
    action: 'drop',
    rule: id,
    in: 'eth0',
    protocol: 'TCP',
    source: '198.51.100.9',
    source_port: 40000,
    target: '10.0.0.5',
    target_port: 443,
  })
  let entries = [entry(rule), entry(nat)]
  await page.route(/\/api\/log(\?|\/|$)/, (route) => route.fulfill({ json: { entries, next: '' } }))
  for (const [id, url] of [
    [rule, /firewall\/rules\?find=/],
    [nat, /nat\/rules\?find=/],
  ]) {
    await page.goto('/logs/firewall/search')
    await page.getByRole('button', { name: 'Search', exact: true }).click()
    await page.locator(`main tbody a[href*="${id === rule ? 'firewall' : 'nat'}/rules"]`).click()
    await expect(page).toHaveURL(url)
  }
  entries = []
  await page.goto('/logs/firewall/search')
  await page.getByRole('button', { name: 'Search', exact: true }).click()
  await expect(page.getByText('and what a limit dropped')).toBeVisible()
})
