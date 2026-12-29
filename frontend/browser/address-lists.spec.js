import { action, dialog, expect, put, row, save, test, toast } from './console.js'

const shot = (page, name) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png`, fullPage: true })

test('address lists are fetched or typed, and used in a rule', async ({ page }) => {
  await page.goto('/definitions/networks')
  const create = async (name, fill) => {
    await page.getByRole('button', { name: 'New network definition…' }).click()
    await dialog(page).getByLabel('Type').selectOption('address_list')
    await dialog(page).getByLabel('Name', { exact: true }).fill(name)
    await fill(dialog(page))
  }
  await create('Bad networks', async (form) => {
    await form.getByLabel('Address of the list').fill('http://example.com/list')
    await form.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(form.getByText('an address that begins with https:// is needed')).toBeVisible()
    await form.getByLabel('Address of the list').fill(process.env.LISTS + '/bad.txt')
    await expect(form.getByLabel('Fetch every (hours)')).toHaveValue('24')
    await expect(form.getByLabel('Networks')).toHaveCount(0)
    await shot(page, 'list-form')
  })
  await save(page)
  await expect(row(page, 'Bad networks')).toContainText('[3 networks]', { timeout: 15000 }) // by itself
  await action(page, row(page, 'Bad networks'), 'Fetch now')
  await toast(page, 'Bad networks: 3 networks')
  await row(page, 'Bad networks')
    .getByRole('button', { name: /^Details/ })
    .click()
  await expect(page.locator('.row-details')).toContainText('10.0.0.0/8') // left out
  await shot(page, 'list-details')

  await create('Bad typed', async (form) => {
    await form.getByLabel('Networks').fill('198.51.100.7 # one\n\nnothing')
    await form.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(form.getByText('line 2 is not an address')).toBeVisible()
    await form
      .getByLabel('Take them from a file')
      .setInputFiles({ name: 'a.txt', mimeType: 'text/plain', buffer: Buffer.from('198.51.100.8\n198.51.100.0/28') })
    await expect(form.getByLabel('Networks')).toHaveValue('198.51.100.8\n198.51.100.0/28')
  })
  await save(page)
  await expect(row(page, 'Bad typed')).toContainText('198.51.100.8/32, 198.51.100.0/28')

  await create('Absent list', async (form) => form.getByLabel('Address of the list').fill(process.env.LISTS + '/none.txt'))
  await save(page)
  await expect(row(page, 'Absent list')).toContainText('[Not fetched]', { timeout: 15000 })

  await create('Brazil', async (form) => {
    await form.getByLabel('Country').selectOption({ label: 'Brazil' })
    await expect(form.getByLabel('Address of the list')).toHaveCount(0)
    await shot(page, 'list-country')
    await form.getByRole('button', { name: 'Cancel' }).click()
    await page.getByRole('button', { name: 'Discard' }).click()
  })

  await page.goto('/protection/firewall/rules')
  await page.getByRole('button', { name: 'New rule…' }).click()
  await put(page, 'Sources', 'Bad networks')
  await put(page, 'Services', 'HTTP')
  await put(page, 'Destinations', 'Any')
  await save(page)

  await page.goto('/')
  await expect(page.getByText('the address list Absent list is empty, it was never fetched: the server has no such file')).toBeVisible({
    timeout: 20000,
  })
})
