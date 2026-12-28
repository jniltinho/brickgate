import { expect, signIn, test } from './console.js'

test('sign-in, refused and accepted, returns to the address that was asked', async ({ page }) => {
  await page.goto('/protection/firewall/rules')
  await signIn(page, 'ana', 'not the password')
  await expect(page.getByText(/wrong/i)).toBeVisible()
  await signIn(page)
  await expect(page.getByRole('heading', { name: 'Firewall' })).toBeVisible()
  await expect(page).toHaveURL(/protection.firewall.rules$/)
  await page.context().storageState({ path: `${process.env.RESULTS}/session.json` })
})

test('an auditor sees everything and changes nothing', async ({ page }) => {
  await page.goto('/definitions/networks?find=Servers')
  await signIn(page, 'aldo')
  await expect(page.getByText('Servers host 000').first()).toBeVisible()
  await expect(page.getByRole('button', { name: /^New/ })).toHaveCount(0)
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
})
