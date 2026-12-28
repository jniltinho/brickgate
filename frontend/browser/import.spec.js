import { expect, keep, row, test } from './console.js'
import { readFileSync } from 'node:fs'

const invented = '../internal/utmimport/testdata/invented.abf.bin'

test('the backup of a UTM is looked at, decided and imported with the keyboard', async ({ page }) => {
  await page.goto('/management/import')
  await page.getByLabel('Backup file of the UTM').setInputFiles({ name: 'x.ebf', mimeType: '', buffer: Buffer.from('Salted__xxxx') })
  await expect(page.getByRole('alert')).toContainText('download it from the UTM without encryption')
  await page.getByLabel('Backup file of the UTM').setInputFiles(invented)
  await expect(page.getByText('What will be imported')).toBeVisible()

  // there are interfaces here, so those of the UTM are linked to them
  await expect(page.getByRole('switch', { name: 'Import interfaces and routes' })).toHaveAttribute('aria-checked', 'false')
  const links = [
    [/^External \(/, 'Internet'],
    [/^Internal \(/, 'LAN'],
  ]
  for (const [of, to] of links) {
    const field = page.getByLabel(of)
    await field.focus()
    await page.keyboard.type(to)
    await expect(field.locator('option:checked')).toHaveText(to)
  }
  await page.getByLabel('New name of PRINTER').focus()
  await page.keyboard.press('Control+A')
  await page.keyboard.type('Second printer')
  await page.keyboard.press('Tab')
  const go = page.getByRole('button', { name: 'Import', exact: true }) // leaving the field used the decisions
  await expect(go).toBeEnabled()

  // what a rule lost is said beside it
  await page.getByLabel('Type').selectOption('Firewall rules')
  await page.getByLabel('State').selectOption('Incomplete')
  await expect(row(page, 'source_mac_addresses')).toContainText('[Off]')
  await expect(page.getByText('Rule 3, which blocks, arrives disabled.')).toBeVisible()
  await page.screenshot({ path: `${process.env.RESULTS}/import.png`, animations: 'disabled' })

  const wait = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download the report' }).click()
  const report = readFileSync(await (await wait).path(), 'utf8')
  expect(report).toContain('here it is called ""Second printer""')
  expect(report).not.toContain('MARKER')

  await go.focus()
  await page.keyboard.press('Enter')
  await keep(page)
  await expect(page.getByText('Result of the import')).toBeVisible()
  await page.goto('/definitions/networks')
  await page.getByLabel('Find').fill('Second printer')
  await expect(row(page, 'Second printer')).toContainText('10.0.0.32')
})
