import { action, dialog, expect, put, row, save, test, unfold } from './console.js'

const line = (page, name) => page.getByRole('row').filter({ has: page.getByRole('checkbox', { name: `Choose ${name}`, exact: true }) })
const question = (page) => page.getByRole('dialog', { name: 'Leave without saving?' })

test('the changelog, the access log and the backups come in pages, of the size that is chosen', async ({ page }) => {
  const made = Array.from({ length: 60 }, (_, i) => ({
    id: 60 - i,
    at: Date.now() - i,
    username: `user${i}`,
    source: '192.0.2.1',
    action: 'sign-in',
    result: 'accepted',
  }))
  await page.route('**/api/events', (r) => r.fulfill({ json: made }))
  await page.goto('/management/access-log')
  const rows = page.locator('tbody tr')
  await page.getByLabel('Lines per page').selectOption('25')
  await expect(rows).toHaveCount(25)
  await page.getByRole('button', { name: 'Next page' }).click()
  await page.getByRole('button', { name: 'Next page' }).click()
  await expect(rows).toHaveCount(10)
  await page.getByLabel('Find').fill('user59')
  await expect(rows).toHaveCount(1)
  for (const path of ['changelog', 'backups']) {
    await page.goto(`/management/${path}`)
    await expect(page.getByLabel('Lines per page')).toHaveValue('25')
  }
})

test('a form is a dialog over the list, and what was typed is not lost by surprise', async ({ page }) => {
  await page.goto('/definitions/services')
  await page.getByRole('link', { name: 'Network definitions' }).click()
  await page.getByLabel('Find').fill('Offices host 001')
  await action(page, line(page, 'Offices host 001'), 'Edit')
  const form = page.getByRole('dialog', { name: 'Edit Offices host 001' })
  expect(await form.evaluate((e) => e.matches(':modal'))).toBe(true)
  await form.getByLabel('Comment').fill('typed')
  for (const leave of [
    () => form.getByLabel('Comment').press('Escape'),
    () => form.getByRole('button', { name: 'Close' }).click(),
    () => form.getByRole('button', { name: 'Cancel' }).click(),
  ]) {
    await leave()
    await question(page).getByRole('button', { name: 'Keep editing' }).click()
    await expect(question(page)).toHaveCount(0)
    await expect(form.getByLabel('Comment')).toHaveValue('typed')
  }
  // another page, with the button of the browser
  await page.evaluate(() => history.back())
  await question(page).getByRole('button', { name: 'Discard the changes' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)

  // without changes nothing is asked
  await page.goto('/definitions/networks')
  await page.getByLabel('Find').fill('Offices host 001')
  await action(page, line(page, 'Offices host 001'), 'Edit')
  await form.getByLabel('Comment').press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('a form over another one is left alone, and the one under it keeps its question', async ({ page }) => {
  await page.goto('/definitions/networks')
  await page.getByRole('button', { name: 'New network definition…' }).click()
  const under = page.getByRole('dialog').first()
  await under.getByLabel('Type').selectOption({ label: 'Network group' })
  await under.getByLabel('Name', { exact: true }).fill('under')
  await under
    .getByRole('button', { name: /^(New|Create)/ })
    .first()
    .click()
  await expect(page.getByRole('dialog')).toHaveCount(2)
  await page.keyboard.press('Escape') // nothing typed in it
  await expect(page.getByRole('dialog')).toHaveCount(1)
  await page.keyboard.press('Escape')
  await question(page).getByRole('button', { name: 'Keep editing' }).click()
  await expect(under.getByLabel('Name', { exact: true })).toHaveValue('under')
})

test('a refused field opens its section', async ({ page }) => {
  await page.goto('/interfaces/interfaces')
  await page.getByRole('button', { name: 'New interface…' }).click()
  await dialog(page).getByLabel('Name', { exact: true }).fill('Refused')
  await dialog(page).getByLabel('Network card').fill('no0')
  await dialog(page).getByLabel('IPv4 address').fill('198.51.100.1/24')
  await unfold(page)
  await dialog(page).getByLabel('MTU').fill('5')
  await unfold(page)
  await expect(dialog(page).getByLabel('MTU')).toBeHidden()
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page).getByLabel('MTU')).toHaveAttribute('aria-invalid', 'true')
})

test('search, order and page are in the address, and Back brings them', async ({ page }) => {
  await page.goto('/definitions/networks')
  await page.getByLabel('Lines per page').selectOption('10')
  await page.getByLabel('Find').fill('host')
  const name = page.getByRole('columnheader', { name: 'Name' })
  await name.getByRole('button').click()
  await name.getByRole('button').click()
  await expect(name).toHaveAttribute('aria-sort', 'descending')
  await page.getByRole('button', { name: 'Next page' }).click()
  await page.getByRole('button', { name: 'Next page' }).click()
  await expect(page.getByText(/^3 \/ \d+$/)).toBeVisible()
  await expect(page.locator('main tbody tr')).toHaveCount(10)
  const first = await page.locator('main tbody tr').first().innerText()
  await page.getByRole('link', { name: 'Service definitions' }).click()
  await expect(page).toHaveURL(/services$/)
  await page.goBack()
  await expect(page.getByLabel('Find')).toHaveValue('host')
  await expect(page.getByText(/^3 \/ \d+$/)).toBeVisible()
  await expect(name).toHaveAttribute('aria-sort', 'descending')
  await expect.poll(() => page.locator('main tbody tr').first().innerText()).toBe(first)
  // another search starts at its first page
  await page.getByLabel('Find').fill('Servers')
  await expect(page.getByText(/^1 \/ \d+$/)).toBeVisible()
  // rules are always in their order
  await page.goto('/protection/firewall/rules')
  await expect(page.locator('main thead th button')).toHaveCount(0)
})

test('the details say what an object has, who uses it and who changed it', async ({ page }) => {
  await page.goto('/definitions/networks')
  await page.getByRole('button', { name: 'New network definition…' }).click()
  await dialog(page).getByLabel('Name', { exact: true }).fill('Camera of the door')
  await dialog(page).getByLabel('IPv4 address').fill('192.0.2.88')
  await save(page)
  await page.goto('/protection/firewall/rules')
  await page.getByRole('button', { name: 'New rule…' }).click()
  await put(page, 'Sources', 'Camera of the door')
  await put(page, 'Services', 'HTTPS')
  await put(page, 'Destinations', 'Internet')
  await save(page)
  await page.goto('/definitions/networks?find=Camera of the door')
  await page.getByRole('button', { name: 'Details of Camera of the door' }).click()
  const details = page.locator('.details')
  await expect(details).toContainText('192.0.2.88')
  await expect(details).toContainText(/by ana, from (127\.0\.0\.1|::1)/)
  await expect(details).toContainText('Network Protection → Firewall → Rules')
  await page.screenshot({ path: `${process.env.RESULTS}/details.png` })
  await details.getByRole('link', { name: /^Rule \d+$/ }).click()
  await expect(page).toHaveURL(/firewall.rules\?find=/)
  await expect(page.locator('main tbody tr')).toHaveCount(1)
  await expect(page.locator('main tbody tr')).toContainText('Camera of the door')
  // what came with the system has no author
  await page.goto('/definitions/services?find=HTTPS&type=fixed')
  await page.getByRole('button', { name: 'Details of HTTPS', exact: true }).click()
  await expect(details).toContainText('It came with the system')
})

test('several objects are turned off, refused and deleted together', async ({ page }) => {
  const choose = async (all) => {
    for (const x of all) await page.getByRole('checkbox', { name: `Choose ${x}`, exact: true }).check()
  }
  const chosen = async (name) => {
    await page.getByRole('button', { name: 'Actions of the chosen ones' }).click()
    await page.getByRole('menuitem', { name, exact: true }).click()
  }
  await page.goto('/protection/firewall/rules')
  const switches = page.locator('main tbody').getByRole('switch')
  await choose(['Rule 1', 'Rule 2', 'Rule 3'])
  await chosen('Turn off')
  for (const i of [0, 1, 2]) await expect(switches.nth(i)).toHaveAttribute('aria-checked', 'false')
  await choose(['Rule 1', 'Rule 3'])
  await chosen('Turn on')
  await expect(switches.nth(0)).toHaveAttribute('aria-checked', 'true')
  await expect(switches.nth(1)).toHaveAttribute('aria-checked', 'false')
  await expect(switches.nth(2)).toHaveAttribute('aria-checked', 'true')

  await page.goto('/definitions/networks')
  for (const [name, address] of [
    ['Spare one', '192.0.2.201'],
    ['Spare two', '192.0.2.202'],
  ]) {
    await page.getByRole('button', { name: 'New network definition…' }).click()
    await dialog(page).getByLabel('Name', { exact: true }).fill(name)
    await dialog(page).getByLabel('IPv4 address').fill(address)
    await save(page)
  }
  await page.getByLabel('Lines per page').selectOption('250')
  await page.getByLabel('Find').fill('Spare')
  await choose(['Spare one', 'Spare two'])
  await page.getByLabel('Find').fill('Servers host 000')
  await choose(['Servers host 000'])
  await chosen('Delete')
  await dialog(page).getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog(page).getByRole('alert')).toContainText('uses Servers host 000')
  await dialog(page).getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('checkbox', { name: 'Choose Servers host 000', exact: true }).uncheck()
  await page.getByLabel('Find').fill('Spare')
  await expect(row(page, 'Spare')).toHaveCount(2)
  await chosen('Delete')
  await dialog(page).getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(row(page, 'Spare')).toHaveCount(0)
})
