import es, { server as esServer } from '../src/es.js'
import ptBR, { server } from '../src/pt-BR.js'
import { dialog, expect, keep, pages, test, toast } from './console.js'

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
  await page.screenshot({ path: `${process.env.RESULTS}/menu.png`, animations: 'disabled' })
  await page.keyboard.press('Escape')
  await expect(menu.getByRole('link', { name: 'OpenVPN' })).toBeHidden()
  await menu.getByRole('button', { name: 'Show the whole menu' }).click()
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
    await page.getByRole('button', { name: 'Apply', exact: true }).click()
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
  const saves = () => page.getByRole('button', { name: 'Apply', exact: true }).click()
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

const box = (page, name) => page.getByRole('region', { name, exact: true })
const apply = (page, name) => box(page, name).getByRole('button', { name: 'Apply', exact: true }).click()

test('settings are applied one box at a time, and what another one has typed stays', async ({ page }) => {
  await page.goto('/protection/firewall/icmp')
  await page.getByLabel('Forward other ICMP').check()
  await apply(page, 'ICMP')
  await toast(page, /saved/i)
  await page.reload()
  await expect(page.getByLabel('Forward other ICMP')).toBeChecked()

  await page.goto('/management/hostname')
  await page.getByLabel('Name servers').fill('192.0.2.53')
  await page.getByRole('textbox', { name: 'Host name' }).fill('fw.example.com')
  await apply(page, 'Host name')
  await toast(page, /saved/i)
  await expect(page.getByLabel('Name servers')).toHaveValue('192.0.2.53')
  await page.reload()
  await expect(page.getByLabel('Name servers')).toHaveValue('')
  await page.goto('/')
  await expect(page.getByText('fw.example.com')).toBeVisible()

  await page.goto('/management/time')
  await page.getByRole('combobox', { name: 'Time zone' }).fill('not a zone')
  await apply(page, 'Time zone')
  await expect(page.getByText('not a time zone such as Europe/Berlin')).toBeVisible()
})

test('SSH: its switch, who comes, how they sign in, their keys and passwords', async ({ page }) => {
  const confirm = async () => {
    const keep = page.getByRole('button', { name: /^keep/i })
    await keep.click()
    await expect(keep).toBeHidden()
  }
  await page.goto('/management/shell')
  await page.getByLabel('Allowed networks').fill('Any')
  await page.getByLabel('Allowed networks').press('Enter')
  await apply(page, 'Shell access')
  await expect(page.getByText('needs a separate acknowledgement')).toBeVisible()
  await expect(page.getByLabel('Open to everyone')).toBeVisible()

  const ways = box(page, 'Authentication')
  await ways.getByLabel('Sign-in of root').selectOption('Never')
  await expect(ways.getByLabel('Password authentication')).toBeChecked() // as the machine does now
  await ways.getByLabel('Password authentication').uncheck()
  await ways.getByLabel('Public key authentication').uncheck()
  await apply(page, 'Authentication')
  await expect(ways.getByText('nobody could sign in')).toBeVisible()
  await ways.getByLabel('Public key authentication').check()
  await apply(page, 'Authentication')
  await confirm()

  const keys = box(page, 'Authorized keys')
  await keys.getByRole('button', { name: 'Add a key' }).click()
  await expect(keys.getByLabel('User', { exact: true })).toHaveValue('ana')
  await keys.getByLabel('Public key', { exact: true }).fill('ssh-ed25519 broken')
  await apply(page, 'Authorized keys')
  await expect(keys.getByText('not a public key')).toBeVisible()

  const passwords = box(page, 'Passwords of the shell users')
  await passwords.getByLabel('User', { exact: true }).selectOption('ana')
  await passwords.getByRole('button', { name: 'Generate a password' }).click()
  const [sent] = await Promise.all([
    page.waitForRequest((r) => r.url().endsWith('/shell/users/ana/password')),
    passwords.getByRole('button', { name: 'Set the password' }).click(),
  ])
  const { password } = sent.postDataJSON()
  await toast(page, /password of ana was changed/i)
  await expect(passwords.getByLabel('New password')).toHaveValue('')
  for (const path of ['config', 'events', 'revisions'])
    expect(await (await page.request.get(`/api/${path}`)).text()).not.toContain(password)

  await page.getByRole('switch', { name: 'SSH' }).click()
  await confirm()
  await expect(page.getByText('SSH is off')).toBeVisible()
  await expect(page.getByText('The SSH server is not running.')).toBeVisible()
})

test('a page fades into the next one, and what is slow shows that it loads', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  await page.goto('/management/backups')
  let answer
  await page.route('**/api/events', async (route) => {
    await new Promise((go) => (answer = go))
    await route.continue()
  })
  await page.evaluate(() => {
    window.faded = new Promise((done) =>
      new MutationObserver(() => document.querySelector('.page-enter-active') && done(true)).observe(document.body, {
        subtree: true,
        childList: true,
        attributes: true,
      }),
    )
  })
  await page.getByRole('link', { name: 'Access log' }).click()
  expect(await page.evaluate(() => window.faded)).toBe(true)
  const turning = page.locator('main [role=status] svg')
  await expect(turning).toBeVisible()
  expect(await turning.evaluate((e) => getComputedStyle(e).animationName)).toBe('spin')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  expect(await turning.evaluate((e) => getComputedStyle(e).animationName)).toBe('none')
  answer()
  await expect(turning).toHaveCount(0)
  await expect(page.getByRole('row').nth(1)).toBeVisible()
})

for (const [language, texts, messages] of [
  ['Português (Brasil)', ptBR, server],
  ['Español', es, esServer],
])
  test(`every text is translated: ${language}`, async ({ page }) => {
    await page.goto('/')
    await choose(page, 'Language', language)
    const known = Object.values({ ...texts, ...messages }).map(
      (s) => new RegExp('^' + s.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{\w+\}/g, '.+') + '…?$', 's'),
    )
    const missing = new Set()
    for (const path of pages) {
      await page.goto(path)
      await expect(page.getByRole('navigation', { name: texts['Main menu'] })).toBeVisible()
      await page.waitForTimeout(150)
      // what the interface itself says: data of the user is in other elements
      const found = await page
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
      for (const x of new Set(found.map((s) => s?.trim()).filter((s) => /\p{L}{3}/u.test(s || ''))))
        if (!known.some((k) => k.test(x))) missing.add(`${path}: ${x}`)
    }
    // names of groups and rules of the tested configuration, of cards, and examples
    const data =
      /: LAN$|: ana$|: ESP$|English|Português|Español|BrickGate (Red|Black|Blue)|LAN \(Network\)|Working hours|Move of the office|search: Reg[rl]a \d+$|Internet|Published|Servers|Offices|Guests|Voice|Cameras|Printers|Laboratory|Management|wan0|lan0|spare0|example|192\.0|tcp -443|Europe\/Berlin|ntp\.org|shell: (root|ana)$|usage-flows: TLS$|BEGIN CERTIFICATE/
    expect([...missing].filter((m) => !data.test(m))).toEqual([])
    await choose(page, texts.Language, 'English')
    await expect(page.getByRole('navigation', { name: 'Main menu' })).toBeVisible()
  })

test('three themes at first, and those that the settings turn on or off', async ({ page }) => {
  const look = (id) => expect(page.locator('html')).toHaveAttribute('data-theme', id)
  const turn = async (...names) => {
    await page.goto('/management/themes')
    const box = page.getByRole('region', { name: 'Themes' })
    for (const name of names) await box.getByRole('switch', { name, exact: true }).click()
    await box.getByRole('button', { name: 'Apply' }).click()
    await toast(page, 'Themes was saved')
  }
  const offered = async (names) => {
    await page.getByRole('button', { name: 'Theme' }).click()
    await expect(page.getByRole('menuitemradio')).toHaveText(names)
    await page.keyboard.press('Escape')
  }
  await page.goto('/')
  await look('brickgate')
  await offered(['BrickGate Red', 'BrickGate Black', 'BrickGate Blue'])
  await turn('Graphite', 'BrickGate Blue')
  await expect(page.getByRole('switch', { name: 'BrickGate Red' })).toBeDisabled()
  await offered(['BrickGate Red', 'BrickGate Black', 'Graphite'])
  await choose(page, 'Theme', 'Graphite')
  await page.reload()
  await look('graphite')
  await turn('Graphite', 'BrickGate Black')
  await look('brickgate')
  await expect(page.getByRole('button', { name: 'Theme' })).toHaveCount(0)
  await turn('BrickGate Black', 'BrickGate Blue')
  await offered(['BrickGate Red', 'BrickGate Black', 'BrickGate Blue'])
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/themes.png`, fullPage: true })
})

test('the charts rise for another period, stand still at a refresh, and for who asked for less motion', async ({ page }) => {
  // how many pictures the first chart shows after something happens
  const pictures = async (happens) => {
    await page.evaluate(() => {
      window.seen = new Set()
      const look = () => {
        if (!window.seen) return
        const canvas = document.querySelector('main canvas')
        if (canvas) window.seen.add(canvas.toDataURL())
        requestAnimationFrame(look)
      }
      look()
    })
    await happens()
    await page.waitForTimeout(1200)
    return page.evaluate(() => {
      const { size } = window.seen
      window.seen = null
      return size
    })
  }
  // every answer has other values
  let scale = 1
  await page.route('**/api/charts/*', async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    scale *= 2
    for (const p of body.points)
      p.traffic = Object.fromEntries(Object.entries(p.traffic).map(([k, v]) => [k, v.map((n, i) => n + scale * (i + 1) * 1e6)]))
    await route.fulfill({ response, json: body })
  })
  const show = (period) => () => page.locator('.tab', { hasText: period }).click()
  await page.clock.install()
  await page.goto('/')
  await expect(page.locator('main canvas')).toHaveCount(4)
  await page.clock.resume()
  expect(await pictures(show('Last day'))).toBeLessThanOrEqual(3)
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  expect(await pictures(show('Last hour'))).toBeGreaterThan(8)
  const refreshed = await pictures(() => page.clock.fastForward(61_000))
  expect(refreshed).toBeGreaterThan(1)
  expect(refreshed).toBeLessThanOrEqual(3)
})

test('the charts of the dashboard have the same frame', async ({ page }) => {
  await page.goto('/')
  const cards = page.locator('.folder > .section')
  await expect(cards).toHaveCount(4)
  const frames = await cards.evaluateAll((all) =>
    all.map((e) => {
      const [card, head] = [getComputedStyle(e), getComputedStyle(e.firstElementChild)]
      return [card.border, card.borderRadius, head.borderBottom, head.backgroundColor].join()
    }),
  )
  expect(new Set(frames).size).toBe(1)
})

test('a console that was opened at the machine returns to its restriction', async ({ page }) => {
  await page.goto('/management/console')
  const back = page.getByRole('button', { name: 'Return to the restriction' })
  await expect(page.getByRole('button', { name: 'Apply', exact: true })).toBeVisible()
  await expect(back).toBeHidden()
  const read = () => page.evaluate(async () => (await (await fetch('/api/config')).json()).objects.find((o) => o.id === 'console'))
  const was = await read()
  const status = await page.evaluate(async (o) => {
    const data = { ...o.data, before: o.data.networks, networks: ['net:any'], allow_any: true }
    const r = await fetch('/api/objects/console', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'brickgate' },
      body: JSON.stringify({ ...o, data }),
    })
    return r.status
  }, was)
  expect(status).toBeLessThan(300)
  await page.reload()
  await expect(page.getByText('This console is open to every address, also from the Internet')).toBeVisible()
  await keep(page)
  await back.click()
  await toast(page, 'The console is restricted again')
  await keep(page)
  await expect(back).toBeHidden()
  const now = await read()
  expect(now.data.networks).toEqual(was.data.networks)
  expect(now.data.before || []).toEqual([])
})
