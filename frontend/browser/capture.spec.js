import { readFile } from 'node:fs/promises'
import { expect, row, test } from './console.js'

test.describe.configure({ mode: 'serial' })

test('packets appear while they are captured, and the file is downloaded', async ({ page }) => {
  await page.goto('/support/capture')
  await page.getByRole('combobox', { name: 'Interface', exact: true }).selectOption({ label: 'LAN' })
  await page.getByLabel('Address or network').fill('10.0.0.5 or port 22')
  await page.getByRole('button', { name: 'Start the capture' }).click()
  await expect(page.getByText('not a valid address or network')).toBeVisible()
  await page.getByLabel('Address or network').fill('10.0.0.5')
  await page.getByLabel('Port', { exact: true }).fill('443')
  const [asked] = await Promise.all([
    page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/api/capture')),
    page.getByRole('button', { name: 'Start the capture' }).click(),
  ])
  expect(asked.postDataJSON()).toMatchObject({ device: 'lan0', hosts: ['10.0.0.5'], port: 443, minutes: 2, whole: false, console: false })
  await expect(row(page, '203.0.113.2:443').first()).toContainText('SYN', { timeout: 2000 })
  await expect(page.getByText('Capturing…')).toBeVisible()
  await page.getByRole('button', { name: 'Stop the capture' }).click()
  await expect(page.getByText('It was stopped.')).toBeVisible()
  const [file] = await Promise.all([page.waitForEvent('download'), page.getByRole('link', { name: 'Download' }).click()])
  expect(file.suggestedFilename()).toMatch(/^capture-\d{8}-\d{6}\.pcap$/)
  expect((await readFile(await file.path())).readUInt32LE(0)).toBe(0xa1b2c3d4)
})

test('a line of the firewall log fills the form', async ({ page }) => {
  await page.goto('/logs/firewall/search')
  const line = page.getByRole('row').filter({ hasText: 'tcp' }).first()
  await line.getByRole('link', { name: 'Capture packets like this one' }).click()
  await expect(page).toHaveURL(/\/support\/capture/)
  await expect(page.getByLabel('Protocol')).toHaveValue('tcp')
  await expect(page.getByLabel('Address or network')).not.toHaveValue('')
  await expect(page.getByLabel('Other end')).not.toHaveValue('')
  await expect(page.getByLabel('Port', { exact: true })).not.toHaveValue('')
})
