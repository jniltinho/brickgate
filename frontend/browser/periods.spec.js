import { action, dialog, expect, put, row, save, test, unfold } from './console.js'

// the state is that of the firewall, so a browser on the other side of the world shows the same
test.use({ timezoneId: 'Pacific/Kiritimati' })

test('a time period is refused, created, used by a rule and kept while in use', async ({ page }) => {
  await page.goto('/definitions/time-periods')
  await page.getByRole('button', { name: 'New time period…' }).click()
  const d = dialog(page)
  await d.getByLabel('Name', { exact: true }).fill('Always open')
  await d.getByLabel('Start time').fill('00:00')
  await d.getByLabel('End time').fill('00:00')
  await expect(d).toContainText('In the time zone of the firewall: ')
  await d.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(d).toContainText('at least one day of the week is needed')
  // the days are chosen with the keyboard
  await d.getByLabel('Monday').focus()
  for (let i = 0; i < 7; i++) {
    await page.keyboard.press('Space')
    await page.keyboard.press('Tab')
  }
  await save(page)
  await expect(row(page, 'Always open')).toContainText('Recurring event')
  await expect(row(page, 'Always open')).toContainText('The whole day: every day [Holds now]')

  // from the form of a rule, which keeps what it had
  await page.goto('/protection/firewall/rules')
  await page.getByRole('button', { name: 'New rule…' }).click()
  await put(page, 'Sources', 'Partner network 01')
  await put(page, 'Services', 'HTTPS')
  await put(page, 'Destinations', 'Internet')
  await dialog(page).getByLabel('Comment').fill('with a period')
  await unfold(page)
  await dialog(page).getByLabel('Time period', { exact: true }).fill('Old maintenance')
  await dialog(page).getByRole('button', { name: 'Create' }).last().click()
  await dialog(page).getByLabel('Type').selectOption('Single event')
  await dialog(page).getByLabel('Start', { exact: true }).fill('2020-05-10T22:00')
  await dialog(page).getByLabel('End', { exact: true }).fill('2020-05-10T21:00')
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page)).toContainText('the end is not after the start')
  await dialog(page).getByLabel('End', { exact: true }).fill('2020-05-11T02:00')
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page).getByRole('button', { name: 'Remove Old maintenance' })).toBeVisible()
  await expect(dialog(page).getByRole('button', { name: 'Remove Partner network 01' })).toBeVisible()
  await save(page)
  await page.getByLabel('Find').fill('with a period')
  const line = row(page, 'with a period')
  await expect(line).toContainText('Old maintenance[Over]')
  await line.getByRole('switch').click()
  await expect(line).toContainText('its time period is over')

  await action(page, line, 'Edit')
  await dialog(page).getByLabel('Time period', { exact: true }).fill('Always open')
  await dialog(page).getByLabel('Time period', { exact: true }).press('Enter')
  await save(page)
  await expect(line).toContainText('Always open[Holds now]')
  await expect(line).not.toContainText('its time period is over')

  await page.goto('/definitions/time-periods')
  await action(page, row(page, 'Always open'), 'Delete')
  await expect(dialog(page)).toContainText('It cannot be deleted while it is used by')
  await dialog(page)
    .getByRole('button', { name: /Close|Cancel/ })
    .last()
    .click()

  await page.goto('/protection/firewall/rules?find=with a period')
  await action(page, line, 'Delete')
  await dialog(page).getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(line).toHaveCount(0)
})

test('the list follows the firewall when a period starts', async ({ page }) => {
  let holds = false
  await page.route('**/api/config', async (route) => {
    const r = await route.fetch()
    const x = await r.json()
    const o = x.objects.find((o) => o.kind === 'rule')
    x.objects.push({
      id: 'soon',
      kind: 'time_period',
      name: 'Soon',
      version: 1,
      data: { type: 'recurring', weekdays: ['mon', 'tue'], from: '22:00', to: '06:00' },
    })
    o.data.period = 'soon'
    x.periods = { soon: holds ? { holds, changes_in: 3600 } : { holds, changes_in: 2 } }
    holds = true
    await route.fulfill({ response: r, json: x })
  })
  await page.goto('/protection/firewall/rules')
  await expect(page.getByText('[Not now]')).toBeVisible()
  await expect(page.getByText('[Holds now]')).toBeVisible()
})
