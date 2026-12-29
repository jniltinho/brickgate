import { expect, test, toast } from './console.js'

const shot = (page, name) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png`, fullPage: true })

test('messages by mail are set up, tried and explained', async ({ page }) => {
  await page.goto('/management/notifications')
  const mail = page.getByRole('region', { name: 'Messages by mail' })
  const account = page.getByRole('region', { name: 'Account and delivery' })
  const apply = mail.getByRole('button', { name: 'Apply' })
  await account.getByRole('button', { name: 'Send a test message' }).click()
  await expect(account.getByRole('alert')).toContainText('fill in the mail server')

  await mail.getByRole('switch').click()
  await apply.click()
  await expect(mail.getByText('at least one recipient is needed')).toBeVisible()
  await mail.getByLabel('Mail server').fill('127.0.0.1')
  await mail.getByLabel('Port').fill('9')
  await mail.getByLabel('User').fill('fw@example.com')
  await mail.getByLabel('Sender').fill('fw@example.com')
  await mail.getByLabel('Recipients').fill('ana@example.com, bia@example.com')
  await apply.click()
  await toast(page, 'was saved')

  await expect(account.getByText('There is none for this server and user')).toBeVisible()
  await account.getByLabel('Password').fill('not a real one')
  await account.getByRole('button', { name: 'Set the password' }).click()
  await expect(account.getByText('There is one. Type another to replace it')).toBeVisible()
  await expect(account.getByLabel('Password')).toHaveValue('')
  await expect(account.getByLabel('Password')).toHaveAttribute('placeholder', /^•+$/) // only a sign that there is one
  await account.getByRole('button', { name: 'Send a test message' }).click()
  await expect(account.getByRole('alert')).toContainText('refused')
  await shot(page, 'notifications')

  // other settings leave the password of the first server
  await mail.getByLabel('Mail server').fill('localhost')
  await apply.click()
  await expect(account.getByText('There is none for this server and user')).toBeVisible()

  await page.getByRole('link', { name: 'What is told' }).click()
  const told = page.getByRole('region', { name: 'What is told' })
  await told.getByLabel('Restart of the machine').uncheck()
  await told.getByRole('button', { name: 'Apply' }).click()
  await toast(page, 'What is told')
  await page.reload()
  await expect(told.getByLabel('Restart of the machine')).not.toBeChecked()
  await shot(page, 'notifications-told')
  await page.goto('/management/notifications')
  await expect(mail.getByLabel('Mail server')).toHaveValue('localhost')
})
