import { action, dialog, expect, row, test, toast } from './console.js'

test.describe.configure({ mode: 'serial' })

const choose = async (scope, label, name) => {
  const field = scope.getByLabel(label, { exact: true })
  await field.fill(name)
  await field.press('Enter')
}
const box = (page, name) => page.getByRole('region', { name, exact: true })

test('the resolver answers chosen networks, never everybody', async ({ page }) => {
  await page.goto('/services/dns')
  await choose(box(page, 'Resolver'), 'Allowed networks', 'Any')
  await box(page, 'Resolver').getByRole('button', { name: 'Apply', exact: true }).click()
  await expect(page.getByText('a resolver that answers everyone would be abused against others')).toBeVisible()
  await page.getByRole('button', { name: 'Remove Any' }).click()
  await choose(box(page, 'Resolver'), 'Allowed networks', 'LAN (Network)')
  await box(page, 'Resolver').getByRole('button', { name: 'Apply', exact: true }).click()
  await toast(page, 'Resolver was saved')
  await page.getByRole('button', { name: 'Empty the cache' }).click()
  await toast(page, 'The cache of the resolver was emptied')
  await page.goto('/services/dns-routes')
  await page.getByRole('button', { name: 'New request route' }).click()
  await dialog(page).getByLabel('Domain', { exact: true }).fill('corp.example.com')
  await dialog(page).getByLabel('Servers', { exact: true }).fill('10.0.0.5')
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(row(page, 'corp.example.com')).toContainText('10.0.0.5')
})

test('a DHCP server, and a lease that becomes a definition', async ({ page }) => {
  await page.goto('/services/dhcp')
  await expect(page.getByText('not by the firewall rules')).toBeVisible()
  await page.getByRole('button', { name: 'New DHCP server' }).click()
  const form = dialog(page)
  await form.getByLabel('Name', { exact: true }).fill('Office')
  await choose(form, 'Interface', 'LAN')
  await form.getByLabel('First address').fill('10.0.0.100')
  await form.getByLabel('Last address').fill('10.0.1.10')
  await form.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(form.getByText('the range is not inside a network of the interface')).toBeVisible()
  await form.getByLabel('Last address').fill('10.0.0.199')
  await form.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(row(page, 'Office')).toContainText('10.0.0.100 – 10.0.0.199')

  await page.goto('/services/leases')
  await action(page, row(page, '10.0.0.150'), 'New definition from the lease')
  await expect(form.getByLabel('Name', { exact: true })).toHaveValue('printer')
  await expect(form.getByLabel('IPv4 address')).toHaveValue('10.0.0.150')
  await expect(form.getByLabel('MAC addresses')).toHaveValue('02:00:00:00:01:50')
  await form.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page)).toHaveCount(0)
  await expect(row(page, '10.0.0.150').getByRole('cell').last()).toHaveText('printer')
})

test('who gets the time', async ({ page }) => {
  await page.goto('/services/ntp')
  await choose(page, 'Allowed networks', 'LAN (Network)')
  await page.getByRole('button', { name: 'Apply', exact: true }).click()
  await toast(page, 'NTP server was saved')
})
