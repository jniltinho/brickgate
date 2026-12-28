import ptBR from '../src/pt-BR.js'
import { dialog, expect, pages, test, toast } from './console.js'

const choose = async (page, menu, name) => {
  await page.getByRole('button', { name: menu, exact: true }).click()
  await page.getByRole('menuitemradio', { name, exact: true }).click()
}

test('menu search', async ({ page }) => {
  await page.goto('/')
  await page.getByLabel('Search the menu').fill('masq')
  const menu = page.getByRole('navigation', { name: 'Main menu' })
  await expect(menu.getByRole('link')).toHaveCount(1)
  await menu.getByRole('link').click()
  await expect(page).toHaveURL(/masquerading$/)
})

test('the menu folds, collapses to icons and stays so, by mouse and by keyboard', async ({ page }) => {
  await page.goto('/')
  for (const theme of ['Classic', 'Graphite']) {
    await choose(page, 'Theme', theme)
    const menu = page.getByRole('navigation', { name: 'Main menu' })
    await menu.getByRole('button', { name: 'Network Protection' }).click()
    await menu.getByRole('link', { name: 'NAT' }).click()
    await expect(menu.getByRole('link', { name: 'NAT' })).toHaveAttribute('aria-current', 'page')
    // one group at a time
    await menu.getByRole('button', { name: 'Management' }).click()
    await expect(menu.getByRole('link', { name: 'NAT' })).toBeHidden()
    await menu.getByRole('button', { name: 'Only the icons' }).click()
    await page.reload()
    await expect(menu.getByRole('button', { name: 'Show the whole menu' })).toBeVisible()
    await expect(menu.getByRole('button', { name: 'Management' })).toHaveAttribute('title', 'Management')
    await menu.getByRole('button', { name: 'Definitions & Users' }).focus()
    await page.keyboard.press('Enter')
    await expect(menu.getByRole('link', { name: 'Overview' })).toBeFocused()
    await page.keyboard.press('Tab')
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(/definitions.networks$/)
    await menu.getByRole('button', { name: 'Remote Access' }).click()
    await expect(menu.getByRole('link', { name: 'OpenVPN' })).toBeVisible()
    await page.screenshot({ path: `${process.env.RESULTS}/menu-${theme}.png`, animations: 'disabled' })
    await page.keyboard.press('Escape')
    await expect(menu.getByRole('link', { name: 'OpenVPN' })).toBeHidden()
    await menu.getByRole('button', { name: 'Show the whole menu' }).click()
  }
  await choose(page, 'Theme', 'Classic')
})

test('a password is generated, seen and copied', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.goto('/definitions/users')
  await page.getByRole('button', { name: 'New user…' }).click()
  const field = dialog(page).getByLabel('Password', { exact: true })
  await dialog(page).getByRole('button', { name: 'Generate a password' }).click()
  await expect(field).toHaveAttribute('type', 'text')
  await dialog(page).getByRole('button', { name: 'Copy' }).click()
  const copied = await page.evaluate(() => navigator.clipboard.readText())
  expect(copied).toHaveLength(20)
  await expect(field).toHaveValue(copied)
})

test('a risky change is confirmed, or undone', async ({ page }) => {
  await page.goto('/management/console')
  const everyone = page.getByRole('button', { name: 'Remove LAN (Network)' })
  const field = page.getByLabel('Allowed networks')
  for (const answer of ['Undo now', 'Keep the change']) {
    await expect(everyone).toBeVisible()
    await field.fill('Offices (Network)')
    await field.press('Enter')
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(page.getByRole('alert').filter({ hasText: 'Without a confirmation' })).toBeVisible()
    await page.getByRole('button', { name: answer }).click()
    await expect(page.getByRole('alert').filter({ hasText: 'Without a confirmation' })).toBeHidden()
    await page.reload()
    await expect(page.getByRole('button', { name: 'Remove Offices (Network)' })).toHaveCount(answer === 'Undo now' ? 0 : 1)
  }
})

test('who would be cut off is asked before the change', async ({ page }) => {
  const sent = []
  // the tests come from this same machine, which always reaches the console: the refusal is made up
  await page.route('**/api/objects/console*', (route) => {
    sent.push(route.request().url())
    return sent.length < 3
      ? route.fulfill({
          status: 428,
          contentType: 'application/problem+json',
          body: '{"detail":"your address 192.0.2.9 would no longer reach the console"}',
        })
      : route.continue()
  })
  await page.goto('/management/console')
  const saves = () => page.getByRole('button', { name: 'Save', exact: true }).click()
  const question = page.getByRole('dialog', { name: 'This may cut you off' })
  await saves()
  await expect(question).toContainText('192.0.2.9')
  await question.getByRole('button', { name: 'Cancel' }).click()
  await expect(question).toBeHidden()
  await saves()
  await question.getByRole('button', { name: 'Save anyway' }).click()
  await expect.poll(() => sent.map((u) => u.includes('leave=true'))).toEqual([false, false, true])
  await expect(question).toBeHidden()
})

test('settings are saved, and what the form does not show stays', async ({ page }) => {
  await page.goto('/protection/firewall/icmp')
  await page.getByLabel('Forward other ICMP').check()
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await toast(page, /saved/i)
  await page.reload()
  await expect(page.getByLabel('Forward other ICMP')).toBeChecked()
  await page.goto('/management/system')
  await page.getByLabel('Host name').fill('fw.example.com')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await toast(page, /saved/i)
  await page.goto('/')
  await expect(page.getByText('fw.example.com')).toBeVisible()
  await page.goto('/management/shell')
  await page.getByLabel('Allowed networks').fill('Any')
  await page.getByLabel('Allowed networks').press('Enter')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('needs a separate acknowledgement')).toBeVisible()
  await expect(page.getByLabel('Open to everyone')).toBeVisible()
})

test('every text is translated', async ({ page }) => {
  await page.goto('/')
  await choose(page, 'Language', 'Português (Brasil)')
  const known = Object.values(ptBR).map(
    (s) => new RegExp('^' + s.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{\w+\}/g, '.+') + '…?$', 's'),
  )
  const missing = new Set()
  for (const path of pages) {
    await page.goto(path)
    await expect(page.getByRole('navigation', { name: 'Menu principal' })).toBeVisible()
    await page.waitForTimeout(150)
    // what the interface itself says: data of the user is in other elements
    const texts = await page
      .locator('h1, h2, th, label, dt, option:not(datalist option), button, nav a, [title], [placeholder], [aria-label]')
      .evaluateAll((all) =>
        all.flatMap((e) => [
          ...(['H1', 'H2', 'TH', 'LABEL', 'DT', 'OPTION', 'BUTTON', 'A'].includes(e.tagName)
            ? [...e.childNodes].filter((n) => n.nodeType === 3 || n.tagName === 'SPAN').map((n) => n.textContent)
            : []),
          e.title,
          e.placeholder,
          e.ariaLabel,
        ]),
      )
    for (const x of new Set(texts.map((s) => s?.trim()).filter((s) => /\p{L}{3}/u.test(s || ''))))
      if (!known.some((k) => k.test(x))) missing.add(`${path}: ${x}`)
  }
  // names of groups and rules of the tested configuration, of cards, and examples
  const data =
    /English|Português|Classic|ADManager|Steel|Graphite|Tape|High contrast|Windows|Mac OS|Matrix|LAN \(Network\)|search: Regra \d+$|Internet|Published|Servers|Offices|Guests|Voice|Cameras|Printers|Laboratory|Management|wan0|lan0|spare0|example|192\.0|tcp -443/
  expect([...missing].filter((m) => !data.test(m))).toEqual([])
  await choose(page, 'Idioma', 'English')
  await expect(page.getByRole('navigation', { name: 'Main menu' })).toBeVisible()
})

test('a theme stays after a reload', async ({ page }) => {
  await page.goto('/')
  await choose(page, 'Theme', 'Graphite')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'graphite')
  await choose(page, 'Theme', 'Classic')
})
