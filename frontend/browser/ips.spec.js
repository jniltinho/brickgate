import { action, dialog, expect, pages, row, save, signIn, test, toast } from './console.js'

test.describe.configure({ mode: 'serial' })
const shot = (page, name) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png`, fullPage: true })
const apply = (page) => page.getByRole('button', { name: 'Apply', exact: true }).click()
const applyBox = (page, name) => page.getByRole('region', { name, exact: true }).getByRole('button', { name: 'Apply' }).click()

test('each state says what to do', async ({ page }) => {
  let state = { state: 'missing', rules: { fetched: '0001-01-01T00:00:00Z', total: 0 }, full: '0001-01-01T00:00:00Z' }
  await page.route('**/api/ips', (route) => route.fulfill({ json: state }))
  await page.goto('/protection/ips')
  await expect(page.getByText('brickgate-snort is not installed')).toBeVisible()
  await expect(page.getByText('apt install brickgate-snort')).toBeVisible()
  await expect(page.getByText('The content of TLS, such as HTTPS')).toBeVisible()

  state = {
    ...state,
    state: 'failed',
    problem: 'Snort ended',
    stopped: true,
    fetch_problem: 'the server answers 503',
    fetch_failed: '2026-12-01T00:00:00Z',
  }
  await expect(page.getByText('Snort ended')).toBeVisible({ timeout: 10000 })
  await expect(page.getByText('is stopped until it works')).toBeVisible()
  await expect(page.getByText('the server answers 503')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Try again' })).toHaveCount(0)

  state = { ...state, state: 'abandoned', stopped: false, held: { total: 12 }, rules: { fetched: '2026-01-01T00:00:00Z', total: 4000 } }
  await expect(page.getByText('It failed too often')).toBeVisible({ timeout: 10000 })
  await expect(page.getByText('more than 7 days old')).toBeVisible()
  await shot(page, 'ips-abandoned')
  await page.route('**/api/ips/rules/accept', (route) => ((state = { ...state, held: undefined }), route.fulfill({ json: state })))
  await page.getByRole('button', { name: 'Use it' }).click()
  await toast(page, 'The new rules were accepted')
  await page.route('**/api/ips/retry', (route) => ((state = { ...state, state: 'starting' }), route.fulfill({ json: state })))
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByText('It is starting').first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Try again' })).toHaveCount(0)
})

test('it is turned on for a network, and gets its rules by itself', async ({ page }) => {
  await page.goto('/protection/ips')
  await expect(page.getByText('Intrusion prevention is off')).toBeVisible()
  await shot(page, 'ips-off')
  await page.getByLabel('Inspect the traffic').check()
  await applyBox(page, 'Protection')
  await expect(page.getByLabel('Protected networks', { exact: true })).toHaveAttribute('aria-invalid', 'true')
  await page.getByLabel('Protected networks', { exact: true }).fill('LAN (Network)')
  await page.getByLabel('Protected networks', { exact: true }).press('Enter')
  await applyBox(page, 'Protection')
  await toast(page, 'Protection was saved')
  await expect(page.getByText('The traffic is inspected')).toBeVisible({ timeout: 20000 })
  await expect(page.getByText('2 of 3 rules')).toBeVisible()
  await expect(page.getByText('1: compiled rule')).toBeVisible()
  await shot(page, 'ips-global')
  await page.getByRole('button', { name: 'Fetch now' }).click()
  await toast(page, 'The rules were fetched')
})

test('the rules of an account need its code, which nothing shows again', async ({ page }) => {
  await page.goto('/protection/ips')
  const code = page.getByLabel('Code (oinkcode)')
  const set = async (value) => {
    await code.fill(value)
    await page.getByRole('button', { name: 'Save the code' }).click()
  }
  await expect(page.getByText('No code is saved')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Remove the code' })).toHaveCount(0)
  await page.getByLabel('Rules from').selectOption('My account')
  await applyBox(page, 'Source of the rules')
  await expect(page.getByText('has to be accepted at snort.org first')).toBeVisible()
  await page.getByLabel('Licence').check()
  await applyBox(page, 'Source of the rules')
  await expect(page.getByText('save the code of the account at snort.org first')).toBeVisible()
  await set('short')
  await expect(page.getByText('a code has 40 characters')).toBeVisible()
  await set('1b'.repeat(20))
  await toast(page, 'The code was saved')
  await expect(code).toHaveValue('')
  await expect(page.getByText('A code is saved')).toBeVisible()
  await expect(code).toHaveAttribute('placeholder', /^•+$/) // only a sign that there is one
  await applyBox(page, 'Source of the rules')
  await toast(page, 'Source of the rules was saved')
  await page.getByRole('button', { name: 'Fetch now' }).click()
  await expect(page.getByText('does not take the code').first()).toBeVisible()
  await expect(page.getByText('Community rules of snort.org')).toBeVisible() // those of before stay
  await set('0a'.repeat(20))
  await expect(page.getByText('Rules of your account at snort.org')).toBeVisible({ timeout: 10000 })
  await shot(page, 'ips-account')
  await page.reload()
  await expect(page.getByText('A code is saved')).toBeVisible()
  await expect(code).toHaveValue('')
  await page.getByRole('button', { name: 'Remove the code' }).click()
  await expect(page.getByText('choose the community rules first')).toBeVisible()
  await page.getByLabel('Rules from').selectOption('Community')
  await applyBox(page, 'Source of the rules')
  await toast(page, 'Source of the rules was saved')
  await page.getByRole('button', { name: 'Remove the code' }).click()
  await expect(page.getByText('No code is saved')).toBeVisible()
  await page.getByRole('button', { name: 'Fetch now' }).click()
  await expect(page.getByText('Community rules of snort.org')).toBeVisible()
})

test('each group has its action', async ({ page }) => {
  await page.goto('/protection/ips/patterns')
  await expect(row(page, 'Servers')).toContainText('1')
  for (const label of ['Block', 'Off', 'Only warn']) {
    await page.getByLabel('Servers').selectOption(label)
    await apply(page)
    await toast(page, 'The attack patterns were saved')
    await page.reload()
    await expect(page.getByLabel('Servers').locator('option:checked')).toHaveText(label)
    await expect(page.getByLabel('Malware').locator('option:checked')).toHaveText('Only warn')
  }
  await page.getByLabel('Protocol anomalies').selectOption('Off')
  await apply(page)
  await toast(page, 'The attack patterns were saved')
  await page.getByRole('switch', { name: 'Block by itself' }).click()
  await page.getByLabel('Days without an alarm').fill('14')
  await apply(page)
  await toast(page, 'The attack patterns were saved')
  const quiet = [
    { group: 'servers', seconds: 5.5 * 86400 },
    { group: 'malware', seconds: 0, blocked: Date.now() },
  ]
  await page.route('**/api/ips', async (route) => {
    const answer = await route.fetch()
    await route.fulfill({ json: { ...(await answer.json()), quiet } })
  })
  await page.reload()
  await expect(page.getByLabel('Days without an alarm')).toHaveValue('14')
  await expect(row(page, 'Servers')).toContainText('5 of 14 days')
  await expect(row(page, 'Malware')).toContainText('blocks by itself since')
  await shot(page, 'ips-patterns')
  await page.unroute('**/api/ips')
  await page.getByRole('switch', { name: 'Block by itself' }).click()
  await apply(page)
  await toast(page, 'The attack patterns were saved')
})

test('a rule is changed by its number, and an exception is made', async ({ page }) => {
  await page.goto('/protection/ips/changed')
  await page.getByRole('button', { name: 'Change a rule…' }).click()
  await dialog(page).getByLabel('Number of the rule').fill('77')
  await expect(dialog(page).getByText('The set has no rule with this number.')).toBeVisible()
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await expect(dialog(page).getByRole('alert')).toBeVisible()
  await dialog(page).getByLabel('Number of the rule').fill('1000003')
  await expect(dialog(page).getByText('PROTOCOL-DNS example query')).toBeVisible()
  await dialog(page).getByLabel('Action').selectOption('Block')
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await toast(page, 'The rule 1000003 was changed')
  await expect(row(page, '1000003')).toContainText('It does nothing: its group is off.')
  await shot(page, 'ips-changed')
  await action(page, row(page, '1000003'), 'Delete')
  await expect(row(page, '1000003')).toHaveCount(0)

  await page.goto('/protection/ips/exceptions')
  await page.getByRole('button', { name: 'New exception…' }).click()
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page).locator('[aria-invalid=true]').first()).toBeVisible()
  await dialog(page).getByRole('button', { name: 'Cancel' }).click()
})

test('an event leads to an exception and to its rule', async ({ page }) => {
  await page.goto('/protection/ips/events')
  await expect(row(page, '1000001')).toContainText('<img src=x onerror=alert(1)>') // text, and nothing else
  await expect(row(page, '1000002')).toHaveCount(1)
  await expect(row(page, '1000002')).toContainText('[2001:db8:66::7]:40000')
  await shot(page, 'ips-events')
  await page.getByLabel('Result').selectOption('Not blocked')
  await page.getByRole('button', { name: 'Search', exact: true }).click()
  await expect(row(page, '1000001')).toHaveCount(0)
  await expect(row(page, '1000003')).toHaveCount(1)
  await page.getByLabel('Result').selectOption('All')
  await page.getByLabel('Rule, message or address').fill('198.51.100.7')
  await page.getByRole('button', { name: 'Search', exact: true }).click()
  await expect(row(page, '1000003')).toHaveCount(0)

  await action(page, row(page, '1000001'), 'Change this rule…')
  await dialog(page).getByLabel('Action').selectOption('Off')
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await toast(page, 'The rule 1000001 was changed')

  await action(page, row(page, '1000001'), 'New exception from this event…')
  for (const [i, name] of ['Scanner', 'Shop', 'Shop port'].entries()) {
    await expect(dialog(page)).toContainText(`Step ${i + 1} of 4: the exception comes after it`)
    await dialog(page).getByLabel('Name', { exact: true }).fill(name)
    await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  }
  await expect(dialog(page)).toContainText('are not inspected any more')
  for (const name of ['Scanner', 'Shop', 'Shop port'])
    await expect(dialog(page).getByRole('button', { name: `Remove ${name}`, exact: true })).toBeVisible()
  await save(page)
  await page.goto('/protection/ips/exceptions')
  await expect(row(page, 'Scanner')).toContainText('Shop port')
  await shot(page, 'ips-exceptions')
  await row(page, 'Scanner').getByRole('switch').click()
  await expect(row(page, 'Scanner').getByRole('switch')).toHaveAttribute('aria-checked', 'false')
})

test('an auditor only looks', async ({ browser, baseURL }) => {
  const page = await (await browser.newContext({ storageState: { cookies: [], origins: [] }, ignoreHTTPSErrors: true, baseURL })).newPage()
  await page.goto('/')
  await signIn(page, 'aldo')
  await expect(page.getByRole('navigation').first()).toBeVisible()
  for (const path of pages.filter((p) => p.startsWith('/protection/ips'))) {
    await page.goto(path)
    await expect(page.getByRole('main')).toBeVisible()
    for (const name of ['Apply', 'Fetch now', 'Save the code', 'Remove the code', /^Actions of/, 'Change a rule…', 'New exception…'])
      await expect(page.getByRole('main').getByRole('button', { name })).toHaveCount(0)
  }
  await page.goto('/protection/ips/events')
  await expect(row(page, '1000002')).toHaveCount(1)
})
