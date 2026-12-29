import { expect, language, signIn, t, test } from './console.js'
import es from '../src/es.js'
import ptBR from '../src/pt-BR.js'

test.describe.configure({ mode: 'serial' })
test.use({ storageState: { cookies: [], origins: [] } })

const password = process.env.PASSWORD
const atMachine = async (page, what = '') => (await page.request.get(`${process.env.MACHINE}/${what}`)).text()
const title = (page, text) => expect(page.getByRole('heading', { level: 1, name: text })).toBeFocused()
const press = (page, name) => page.getByRole('button', { name, exact: true }).click()
const shot = (page, name) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/${name}.png` })

async function enter(page) {
  await page.goto('/')
  await page.getByLabel('Setup code').fill((await atMachine(page)).toLowerCase())
  await page.keyboard.press('Enter')
  await title(page, 'Who manages this firewall?')
}

test('only the code of the screen opens it, and a new one ends the session', async ({ page }) => {
  await page.goto('/management/console')
  await expect(page.getByLabel('Setup code')).toBeFocused()
  await shot(page, 'setup-welcome')
  await page.getByLabel('Setup code').fill('AAAA-AAAA')
  await press(page, 'Next')
  await expect(page.getByText('this is not the code on the screen of the firewall now')).toBeVisible()
  await enter(page)
  await page.getByLabel('User name').fill('ana')
  await atMachine(page) // somebody asks for another
  await page.getByLabel('Password', { exact: true }).fill(password)
  await press(page, 'Next')
  await expect(page.getByText('Your answers are still here')).toBeVisible()
  await page.getByLabel('Setup code').fill(await atMachine(page))
  await press(page, 'Next')
  await expect(page.getByLabel('User name')).toHaveValue('ana')
})

test('refused answers stay beside their field; going back and loading again keep the rest', async ({ page }) => {
  await enter(page)
  await page.getByLabel('Password', { exact: true }).fill('short')
  await press(page, 'Next')
  await expect(page.getByLabel('Password', { exact: true })).toBeFocused()
  await expect(page.getByLabel('Password', { exact: true })).toHaveAttribute('aria-invalid', 'true')
  await page.getByLabel('Password', { exact: true }).fill(password)
  await shot(page, 'setup-admin')
  await press(page, 'Next')
  await title(page, 'How does it reach the Internet?')
  await page.getByLabel('With a fixed address').check()
  await page.getByLabel('Address and network').fill('10.0.0.200/16')
  await page.getByLabel('Gateway').fill('10.0.0.254')
  await page.getByLabel('Name servers').fill('192.0.2.53')
  await press(page, 'Next')
  await expect(page.getByText('overlaps the internal network 10.0.0.0/24')).toBeVisible()
  await shot(page, 'setup-overlap')
  await page.getByLabel('Address and network').fill('203.0.113.1/24')
  await page.getByLabel('Gateway').fill('203.0.113.2')
  await press(page, 'Next')
  await title(page, 'What do the computers inside get?')
  await shot(page, 'setup-inside')
  if (process.env.SCREENS) await page.screenshot({ path: `${process.env.SCREENS}/setup.png`, animations: 'disabled' })
  await press(page, 'Next')
  await title(page, 'What may they reach outside?')
  await shot(page, 'setup-access')
  await press(page, 'Next')
  await title(page, 'Is this right?')
  await expect(page.getByText('203.0.113.1/24, gateway 203.0.113.2')).toBeVisible()
  await shot(page, 'setup-review')

  await page.getByRole('button', { name: 'Change: Internet' }).click()
  await page.getByLabel('Network card').selectOption('spare0')
  await expect(page.getByLabel('Gateway')).toHaveValue('203.0.113.2')
  for (let i = 0; i < 3; i++) await press(page, 'Next')
  await expect(page.getByText('spare0, 203.0.113.1/24')).toBeVisible()

  await page.reload()
  await title(page, 'Who manages this firewall?')
  await expect(page.getByLabel('Password', { exact: true })).toHaveValue('')
  await page.getByLabel('Password', { exact: true }).fill(password)
  await press(page, 'Next')
  await expect(page.getByLabel('Address and network')).toHaveValue('203.0.113.1/24')
  expect(await page.evaluate(() => JSON.stringify(sessionStorage))).not.toContain(password)
})

test('another address server is told', async ({ page }) => {
  await page.route('**/api/setup', async (route) => {
    const r = await route.fetch()
    await route.fulfill({ response: r, json: { ...(await r.json()), other: '10.0.0.9' } })
  })
  await enter(page)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await press(page, 'Next')
  await title(page, 'How does it reach the Internet?')
  await press(page, 'Next')
  await expect(page.getByLabel('Give addresses to the computers')).not.toBeChecked()
  await expect(page.getByText('10.0.0.9 gives addresses in this network already')).toBeVisible()
})

for (const [width, height, deviceScaleFactor] of [
  [1366, 768, 1],
  [1920, 1080, 1],
  [3840, 2160, 1],
])
  test.describe(`${width}x${height}`, () => {
    test.use({ viewport: { width, height: height - Math.round(height / 9) }, deviceScaleFactor })
    for (const [language, own, next, end] of [
      ['pt-BR', 'Senha', 'Avançar', 'Configurar'],
      ['es', es.Password, es.Next, es['Set up']],
    ])
      test(`nothing is cut off in ${language}`, async ({ page }) => {
        await enter(page)
        await page.evaluate((l) => localStorage.setItem('brickgate.lang', l), language)
        await page.reload()
        await page.getByLabel(own, { exact: true }).fill(password)
        for (let i = 0; i < 4; i++) {
          const wide = await page
            .locator('main')
            .evaluate((e) => [e, ...e.querySelectorAll('section, .steps, .content')].map((x) => x.scrollWidth - x.clientWidth))
          expect(Math.max(...wide)).toBeLessThanOrEqual(0)
          await expect(page.locator('.drawing')).toBeVisible({ visible: width >= 1600 })
          await shot(page, `setup-${language}-${width}-${i}`)
          const step = await page.getByRole('heading', { level: 1 }).textContent()
          await press(page, next)
          await expect(page.getByRole('heading', { level: 1 })).not.toHaveText(step)
        }
        await expect(page.getByRole('button', { name: end, exact: true })).toBeVisible()
        await shot(page, `setup-${language}-${width}-4`)
      })
  })

// the steps of docs/install-guide.md
if (process.env.SCREENS)
  for (const [lang, texts, folder] of [
    ['en', null, ''],
    ['pt-BR', ptBR, '/pt-BR'],
  ])
    test(`pictures ${lang}`, async ({ page }) => {
      await page.addInitScript((l) => localStorage.setItem('brickgate.lang', l), lang)
      await page.setViewportSize({ width: 1600, height: 900 })
      const picture = async (name) => {
        await page.mouse.move(0, 0)
        await page.screenshot({
          path: `${process.env.SCREENS}${folder}/install-web-${name}.png`,
          animations: 'disabled',
          clip: { x: 180, y: 32, width: 1240, height: 660 },
        })
      }
      const code = await atMachine(page)
      language.texts = texts
      const next = () => press(page, t('Next'))
      await page.goto('/')
      await page.getByLabel(t('Setup code')).fill(code)
      await picture('1-code')
      await next()
      await title(page, t('Who manages this firewall?'))
      await page.getByLabel(t('Password'), { exact: true }).fill(password)
      await picture('2-administrator')
      await next()
      await title(page, t('How does it reach the Internet?'))
      await picture('3-internet')
      await next()
      await title(page, t('What do the computers inside get?'))
      await picture('4-inside')
      await next()
      await title(page, t('What may they reach outside?'))
      await picture('5-access')
      await next()
      await title(page, t('Is this right?'))
      await picture('6-review')
      // the machine is needed once more: only the page believes that this is the end
      let kept = false
      await page.route('**/api/setup/apply', (route) => route.fulfill({ json: { revision: 1 } }))
      await page.route('**/api/setup/confirm', (route) =>
        kept ? route.fulfill({ status: 204 }) : route.fulfill({ status: 503, json: {} }),
      )
      await press(page, t('Set up'))
      await expect(page.getByRole('button', { name: t('Set up'), exact: true })).toBeHidden()
      await picture('7-applying')
      kept = true
      await title(page, t('The firewall is ready'))
      await page.getByText(process.env.CONSOLE).evaluate((e) => (e.textContent = 'https://10.0.0.1:4444')) // not the port of this test
      await picture('8-ready')
      language.texts = null
    })

test('by keyboard to the end, over a network outside that is the one inside', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByLabel('Setup code')).toBeFocused()
  await page.keyboard.type(await atMachine(page))
  await page.keyboard.press('Enter')
  await title(page, 'Who manages this firewall?')
  await page.keyboard.press('Tab')
  await page.keyboard.press('ControlOrMeta+a')
  await page.keyboard.type('ana')
  await page.keyboard.press('Tab')
  await page.keyboard.type(password)
  await page.keyboard.press('Enter')
  await title(page, 'How does it reach the Internet?')
  await page.keyboard.press('Tab')
  await page.keyboard.press('ArrowDown')
  await expect(page.getByLabel('Address and network')).toBeVisible()
  await page.keyboard.press('ArrowUp')
  await expect(page.getByLabel('Address and network')).toBeHidden()
  for (const next of ['What do the computers inside get?', 'What may they reach outside?', 'Is this right?']) {
    const button = page.getByRole('button', { name: 'Next', exact: true })
    for (let i = 0; i < 12 && !(await button.evaluate((e) => e === document.activeElement)); i++) await page.keyboard.press('Tab')
    await page.keyboard.press('Enter')
    await title(page, next)
  }

  await atMachine(page, '?outside=10.0.0.77/24')
  await press(page, 'Set up')
  await expect(page.getByRole('alert')).toContainText('the network outside gave the address 10.0.0.77/24')
  await shot(page, 'setup-undone')

  // the same, and the change cuts the browser off before it is answered
  await page.route('**/api/setup/apply', async (route) => {
    await route.fetch()
    await route.abort()
  })
  await press(page, 'Set up')
  await expect(page.getByRole('alert')).toBeHidden()
  await expect(page.getByRole('alert')).toContainText('the network outside gave the address 10.0.0.77/24')

  await atMachine(page, '?outside=-') // and here it is kept, although the answer was lost
  await press(page, 'Set up')
  await expect(page.getByText('Waiting for an address from the network outside')).toBeVisible()
  await shot(page, 'setup-waiting')
  await page.reload() // the change waits, and is followed again
  await expect(page.getByRole('button', { name: 'Finish without it' })).toBeVisible()
  await atMachine(page, '?outside=203.0.113.1/24')
  await title(page, 'The firewall is ready')
  await shot(page, 'setup-done')
  await press(page, 'Write the first rules')
  await signIn(page)
  await expect(page).toHaveURL(/firewall\/rules$/)
  await expect(page.getByText('Made by the first setup')).toBeVisible()
  expect((await page.request.get('/api/setup')).status()).toBe(404)
})
