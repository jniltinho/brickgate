import { createHmac } from 'node:crypto'
import { action, dialog, expect, row, signIn, test, toast } from './console.js'

test.describe.configure({ mode: 'serial' })
test.use({ storageState: { cookies: [], origins: [] } })

// an application for codes
function code(secret, later = 0) {
  const bits = [...secret].map((c) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0')).join('')
  const step = Buffer.alloc(8)
  step.writeBigInt64BE(BigInt(Math.floor(Date.now() / 30000) + later))
  const h = createHmac('sha1', Buffer.from(bits.match(/.{8}/g).map((b) => parseInt(b, 2))))
    .update(step)
    .digest()
  return String((h.readUInt32BE(h[19] & 15) & 0x7fffffff) % 1e6).padStart(6, '0')
}
const shot = (page, name) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })

async function setUp(page) {
  const secret = (await page.locator('code').textContent()).replaceAll(' ', '')
  const field = page.getByLabel('Code of the application')
  await field.fill('000000')
  await page.getByRole('button', { name: 'Turn on' }).click()
  await expect(page.getByText('this code is not valid', { exact: false })).toBeVisible()
  await field.fill(code(secret))
  await shot(page, 'factor-setup')
  await page.getByRole('button', { name: 'Turn on' }).click()
  await expect(page.getByText('Keep these recovery codes')).toBeVisible()
  await shot(page, 'factor-codes')
  const codes = await page.locator('li', { hasText: /^\w{4}(-\w{4}){3}$/ }).allTextContents()
  expect(codes).toHaveLength(10)
  await page.getByRole('button', { name: 'I kept them' }).click()
  return { secret, codes }
}
async function enter(page, text) {
  await page.getByLabel('Code of the application').fill(text)
  await page.getByRole('button', { name: 'Sign in' }).click()
}

test('a second factor is turned on, asked for, demanded and removed', async ({ page, browser }) => {
  await page.goto('/management/console')
  await signIn(page)
  await page.getByRole('button', { name: 'ana', exact: true }).click()
  const { secret, codes } = await setUp(page)
  await expect(dialog(page)).toHaveCount(0)

  await page.getByRole('button', { name: 'Sign out' }).click()
  await signIn(page)
  await enter(page, '000000')
  await expect(page.getByText('this code is not valid, or was used before')).toBeVisible()
  await shot(page, 'factor-signin')
  await enter(page, code(secret, 1))
  await page.getByLabel('Demand a second factor').check()
  await page.getByRole('button', { name: 'Apply', exact: true }).click()
  await toast(page, 'was saved')

  const other = await (await browser.newContext({ baseURL: new URL(page.url()).origin, ignoreHTTPSErrors: true })).newPage()
  await other.goto('/definitions/networks?find=Servers')
  await signIn(other, 'aldo')
  await expect(other.getByText('This firewall demands one from every account')).toBeVisible()
  await expect(other.getByRole('navigation')).toHaveCount(0)
  await shot(other, 'factor-demanded')
  await setUp(other)
  await expect(other.getByText('Servers host 000').first()).toBeVisible()
  await other.context().close()

  await page.goto('/definitions/users')
  await expect(row(page, 'aldo')).toContainText('On')
  await action(page, row(page, 'aldo'), 'Remove the second factor')
  await dialog(page).getByRole('button', { name: 'Remove', exact: true }).click()
  await toast(page, 'The second factor of aldo was removed')

  await page.getByRole('button', { name: 'Sign out' }).click()
  await signIn(page)
  await enter(page, codes[0])
  await page.getByRole('button', { name: 'ana', exact: true }).click()
  await dialog(page).getByLabel('Code of the application, or a recovery code').fill(codes[1])
  await dialog(page).getByRole('button', { name: 'Turn off' }).click()
  await expect(page.getByText('This firewall demands one from every account')).toBeVisible()
})
