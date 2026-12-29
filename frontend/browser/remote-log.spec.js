import { expect, test, toast } from './console.js'

test('the firewall log is sent to a server, which is tried, refused and turned off', async ({ page }) => {
  await page.goto('/logs/firewall/live')
  await page.getByRole('link', { name: 'Remote log', exact: true }).first().click()
  const box = page.getByRole('region', { name: 'Remote log' })
  const sending = page.getByRole('region', { name: 'Delivery' })
  const apply = box.getByRole('button', { name: 'Apply' })
  const save = async () => {
    const saved = page.waitForResponse((r) => r.request().method() === 'PUT' && r.ok())
    await apply.click()
    await saved
    await expect(apply).toBeEnabled()
  }
  const send = sending.getByRole('button', { name: 'Send a test message' })
  await expect(box).toContainText('With TCP and UDP the messages go in clear')
  await send.click()
  await expect(sending.getByRole('alert')).toContainText('fill in the log server')

  await box.getByRole('switch').click()
  await apply.click()
  await expect(box.getByText('not the name or the address of a server')).toBeVisible()
  await box.getByLabel('Log server').fill('127.0.0.1')
  await box.getByLabel('Port').fill('9')
  await box.getByLabel('Authority').fill('not a certificate')
  await apply.click()
  await expect(box.getByText('one certificate in PEM is needed')).toBeVisible()

  // another protocol has no authority, and what was typed there is not sent
  await box.getByLabel('Protocol').selectOption('TCP')
  await expect(box.getByLabel('Authority')).toHaveCount(0)
  await save()
  await send.click()
  await expect(sending.getByRole('alert')).toContainText('refused')

  await box.getByLabel('Port').fill(process.env.LOG_PORT)
  await save()
  await expect(sending.getByRole('alert')).toHaveCount(0)
  await send.click()
  await toast(page, 'was sent to the log server')
  await box.getByLabel('Protocol').selectOption('UDP')
  await save()
  await send.click()
  await toast(page, 'only the log server knows')

  await box.getByRole('switch').click()
  await save()
  await page.reload()
  await expect(box.getByRole('switch')).not.toBeChecked()
})
