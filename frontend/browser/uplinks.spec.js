import { expect, keep, row, save, test, toast } from './console.js'

const shot = (page, name) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png`, fullPage: true })

test('two uplinks are ordered, watched and switched', async ({ page }) => {
  test.setTimeout(120000)
  await page.goto('/interfaces/interfaces')
  await page.getByRole('button', { name: 'New interface…' }).click()
  const form = page.getByRole('dialog')
  await form.getByLabel('Name', { exact: true }).fill('Radio')
  await form.getByLabel('Network card').fill('spare0')
  await form.getByLabel('IPv4', { exact: true }).selectOption('static')
  await form.getByLabel('IPv4 address').fill('192.0.2.1/24')
  await form.getByLabel('IPv4 default gateway').fill('192.0.2.2')
  await save(page)
  await row(page, 'Radio').getByRole('switch').click()
  await toast(page, 'first put both interfaces in the uplinks')

  await page.goto('/interfaces/uplinks')
  const box = page.getByRole('region', { name: 'Uplinks', exact: true })
  const apply = box.getByRole('button', { name: 'Apply' })
  await expect(page.getByText('The uplinks are not watched.')).toBeVisible()
  const field = box.getByLabel('Interfaces', { exact: true })
  for (const name of ['Radio', 'Internet']) {
    await field.fill(name)
    await field.press('Enter')
  }
  await box.getByRole('button', { name: 'Move Internet up' }).click()
  await expect(box.getByRole('listitem').first()).toContainText('Internet')
  await box.getByLabel('Watch and switch').check()
  await box.getByLabel('Monitored addresses').fill('198.51.100.53')
  await box.getByLabel('Failed after').fill('1')
  await apply.click()
  await expect(box.getByText('it goes from 2 to 60 seconds')).toBeVisible()
  await box.getByLabel('Failed after').fill('3')
  await apply.click()
  await toast(page, 'Uplinks was saved')
  await keep(page)

  await page.goto('/interfaces/interfaces')
  await row(page, 'Radio').getByRole('switch').click()
  await keep(page)

  await page.goto('/interfaces/uplinks')
  const state = page.getByRole('region', { name: 'State' })
  const line = (name) => state.getByRole('row').filter({ hasText: name }).filter({ hasText: 'IPv4' })
  await expect(line('Internet')).toContainText('In use', { timeout: 15000 })
  await expect(line('Radio')).toContainText('Works', { timeout: 15000 })
  await expect(line('Radio')).toContainText('198.51.100.53')

  // an address that only the second one reaches
  await box.getByLabel('Monitored addresses').fill('198.51.100.66')
  await apply.click()
  await toast(page, 'Uplinks was saved')
  await expect(line('Radio')).toContainText('In use', { timeout: 20000 })
  await expect(line('Internet')).toContainText('No answer')
  await expect(page.getByRole('region', { name: 'Switches' }).getByRole('row').filter({ hasText: '198.51.100.66' })).toContainText(
    'It did not answer',
  )
  await shot(page, 'uplinks')

  await page.goto('/')
  await expect(page.getByText('IPv4 goes out through Radio, because Internet does not work')).toBeVisible({ timeout: 20000 })
  await expect(page.getByRole('region', { name: 'Uplinks' }).getByRole('row').filter({ hasText: 'Radio' })).toContainText('In use')
  // the card stays above the charts
  const end = async (l) => l.evaluate((e) => Math.round(e.getBoundingClientRect().bottom))
  expect(await end(page.getByRole('region', { name: 'Uplinks' }))).toBeLessThanOrEqual(
    await end(page.locator('section', { hasText: 'This firewall' }).first()),
  )
  await shot(page, 'uplinks-dashboard')
})
