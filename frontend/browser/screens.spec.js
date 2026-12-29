import { readFileSync } from 'node:fs'
import ptBR from '../src/pt-BR'
import { action, dialog, expect, keep, language, put, row, save, t, test, unfold } from './console.js'

// The pictures of the README, from the invented configuration of internal/sample: make screenshots
test.skip(!process.env.SCREENS, 'only for make screenshots')

test('updates', async ({ page }) => {
  await page.goto('/management/updates')
  await page.getByRole('button', { name: 'Install all' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Install', exact: true }).click()
  await page.getByRole('button', { name: 'Show the output' }).click()
  await expect(page.getByRole('log')).toContainText('Setting up openssl')
  await page.screenshot({ path: `${process.env.SCREENS}/updates.png`, animations: 'disabled' })
})
test.use({ viewport: { width: 1600, height: 900 }, deviceScaleFactor: 1.5 }) // sharp on a screen of 4K

for (const [name, path] of [
  ['dashboard', '/'],
  ['rules', '/protection/firewall/rules'],
  ['nat', '/protection/nat/rules'],
  ['live-log', '/logs/firewall/live'],
  ['definitions', '/definitions/networks'],
]) {
  test(name, async ({ page }) => {
    // the dashboard shows this computer and even steps: here they are a small firewall and a day at work
    await page.route('**/api/status', async (route) => {
      const x = await (await route.fetch()).json()
      const rate = { lan0: [18e6, 241e6], wan0: [246e6, 21e6] }
      x.links = x.links.map((l) => ({ ...l, in: rate[l.name]?.[0] || 0, out: rate[l.name]?.[1] || 0 }))
      await route.fulfill({
        json: {
          ...x,
          system: 'Debian GNU/Linux 13 (trixie)',
          uptime: 1.9e6,
          cpu: 14,
          memory: [1.3 * 2 ** 30, 4 * 2 ** 30],
          disk: [3.1 * 2 ** 30, 32 * 2 ** 30],
          clients: 9,
          warnings: [],
        },
      })
    })
    await page.route('**/api/charts/*', async (route) => {
      const x = await (await route.fetch()).json()
      x.points = x.points.map((p, i) => {
        const w = 1 + 0.35 * Math.sin(i / 7) + 0.2 * Math.sin(i / 2.3) + 0.1 * Math.sin(i * 1.7)
        return {
          ...p,
          cpu: 12 * w,
          memory: 32 + w,
          allowed: 5200 * w,
          blocked: 420 + 150 * Math.sin(i / 3),
          clients: 7 + Math.round(2 * Math.sin(i / 9)),
          traffic: { wan0: [210e6 * w, 24e6 * w], lan0: [24e6 * w, 210e6 * w] },
        }
      })
      await route.fulfill({ json: x })
    })
    await page.goto(path)
    await expect(page.locator('main')).toBeVisible()
    await page.waitForTimeout(4000) // the charts and the log fill
    await page.screenshot({ path: `${process.env.SCREENS}/${name}.png`, animations: 'disabled' })
  })
}

// the steps of docs/site-to-site-{openvpn,ipsec,wireguard}.md: both ends are made in this one firewall
const english = {
  folder: '',
  branch: 'Branch',
  branchNet: 'Branch office',
  branchHost: 'Branch firewall',
  branchId: 'branch.example.com',
  main: 'Headquarters',
  mainNet: 'Head office',
  mainHost: 'Head office firewall',
  mainId: 'office.example.com',
  guests: 'Guests',
}
const portuguese = {
  folder: '/pt-BR',
  branch: 'Filial',
  branchNet: 'Rede da filial',
  branchHost: 'Firewall da filial',
  branchId: 'filial.example.com',
  main: 'Matriz',
  mainNet: 'Rede da matriz',
  mainHost: 'Firewall da matriz',
  mainId: 'matriz.example.com',
  guests: 'Visitantes',
}
for (const [lang, texts, is] of [
  ['en', null, english],
  ['pt-BR', ptBR, portuguese],
])
  test(`site-to-site ${lang}`, async ({ page }) => {
    language.texts = texts
    await page.addInitScript((l) => localStorage.setItem('brickgate.lang', l), lang)
    await page.setViewportSize({ width: 1600, height: 1400 }) // the whole form of IPsec
    const on = async (name) => {
      await row(page, name).getByRole('switch').click()
      await keep(page)
      await expect(row(page, name).getByRole('switch')).toBeChecked()
    }
    const shot = async (name, what = dialog(page)) => {
      await page.mouse.move(0, 0)
      await what.screenshot({ path: `${process.env.SCREENS}${is.folder}/site-to-site-${name}.png`, animations: 'disabled' })
    }
    const define = async (type, name, address) => {
      await page.goto('/definitions/networks')
      await page.getByRole('button', { name: t('New network definition…') }).click()
      await dialog(page).getByLabel(t('Type')).selectOption(type)
      await dialog(page).getByLabel(t('Name'), { exact: true }).fill(name)
      await dialog(page)
        .getByLabel(t(type === 'host' ? 'IPv4 address' : 'IPv4 network'))
        .fill(address)
      if (name === is.branchNet) await shot('network')
      await save(page)
    }
    await define('network', is.branchNet, '10.9.0.0/24')
    await define('network', is.mainNet, '10.200.0.0/24')
    await define('host', is.branchHost, '198.51.100.7')
    await define('host', is.mainHost, '203.0.113.200')

    const connection = async (kind, name) => {
      await page.goto('/site-to-site/' + kind)
      await page.getByRole('button', { name: t('New connection') }).click()
      await dialog(page).getByLabel(t('Name'), { exact: true }).fill(name)
      await put(page, 'Local networks', 'LAN (Network)')
    }
    const up = async (kind) => {
      await page.route('**/api/sites', async (route) => {
        const list = await (await route.fetch()).json()
        const now = { state: 'up', peer: '198.51.100.7', since: new Date(Date.now() - 5.2e6).toISOString(), received: 48e6, sent: 310e6 }
        await route.fulfill({ json: list.map((s) => ({ id: s.id, public_key: s.public_key, ...now })) })
      })
      await page.goto('/site-to-site/' + kind)
      await expect(row(page, is.branch).first()).toContainText(t('Up'))
      await shot(kind + '-up', row(page, is.branch).first())
      await page.unroute('**/api/sites')
    }

    await connection('openvpn', is.branch)
    await dialog(page).getByLabel(t('This end is')).selectOption('server')
    await dialog(page).getByLabel(t('Public address')).fill('vpn.example.com')
    await put(page, 'Listen on', 'Internet (Address)')
    await put(page, 'Remote networks', is.branchNet)
    await shot('openvpn-server')
    await save(page)
    await on(is.branch)
    await expect(row(page, is.branch)).toContainText(t('Waits for the file or key'))
    await action(page, row(page, is.branch), 'File for the other end')
    await shot('openvpn-file')
    const [file] = await Promise.all([
      page.waitForEvent('download'),
      dialog(page)
        .getByRole('button', { name: t('Make and download') })
        .click(),
    ])
    await expect(dialog(page)).toHaveCount(0)
    await connection('openvpn', is.main)
    await dialog(page).getByLabel(t('This end is')).selectOption('client')
    await put(page, 'Remote networks', is.mainNet)
    await shot('openvpn-client')
    await save(page)
    await action(page, row(page, is.main), 'Import the file')
    await dialog(page)
      .locator('input[type=file]')
      .setInputFiles({ name: is.branch + '.ovpn', mimeType: 'text/plain', buffer: readFileSync(await file.path()) })
    await shot('openvpn-import')
    await dialog(page)
      .getByRole('button', { name: t('Cancel'), exact: true })
      .click()
    await up('openvpn')
    await page.goto('/site-to-site/openvpn')
    for (const name of [is.branch, is.main]) {
      // the same networks go into IPsec next
      await action(page, row(page, name), 'Delete')
      await dialog(page)
        .getByRole('button', { name: t('Delete'), exact: true })
        .click()
      if (name === is.branch) await keep(page) // it was on
      await expect(row(page, name)).toHaveCount(0)
    }

    for (const [name, type, gateway, remote, mine, theirs] of [
      [is.branch, 'Respond only', is.branchHost, is.branchNet, is.mainId, is.branchId],
      [is.main, 'Initiate connection', is.mainHost, is.mainNet, is.branchId, is.mainId],
    ]) {
      await connection('ipsec', name)
      await put(page, 'Remote gateway', gateway)
      await dialog(page).getByLabel(t('Gateway type')).selectOption(t(type))
      await put(page, 'Remote networks', remote)
      await put(page, 'Local interface', 'Internet')
      await unfold(page, 'Advanced')
      await dialog(page).getByLabel(t('Local identity')).fill(mine)
      await dialog(page).getByLabel(t('Remote identity')).fill(theirs)
      await shot(name === is.branch ? 'ipsec-waits' : 'ipsec-connects')
      await dialog(page)
        .getByRole('button', { name: t('Save'), exact: true })
        .click()
      await expect(dialog(page).getByRole('heading', { name: t('Preshared key of {name}', name) })).toBeVisible()
      if (name === is.branch) {
        await dialog(page).getByLabel(t('Key'), { exact: true }).fill('an-invented-key-for-the-picture')
        await shot('ipsec-key')
      }
      await dialog(page)
        .getByRole('button', { name: t('Cancel'), exact: true })
        .click()
      if (name === is.branch) await on(name)
    }
    await up('ipsec')

    await page.setViewportSize({ width: 1600, height: 900 })
    await page.goto('/protection/firewall/rules')
    await page.getByRole('button', { name: t('New rule') + '…' }).click()
    await put(page, 'Sources', is.branchNet)
    await put(page, 'Services', 'HTTPS')
    await put(page, 'Destinations', 'LAN (Network)')
    await shot('rule')
    await dialog(page)
      .getByRole('button', { name: t('Cancel'), exact: true })
      .click()

    // the other language makes its own
    const remove = async (path, name, confirm) => {
      await page.goto(path)
      await action(page, row(page, name).first(), 'Delete')
      await dialog(page)
        .getByRole('button', { name: t('Delete'), exact: true })
        .click()
      if (confirm) await keep(page)
      await expect(dialog(page)).toHaveCount(0)
    }
    await remove('/site-to-site/ipsec', is.branch, true)
    await remove('/site-to-site/ipsec', is.main)

    // the same networks again; the keys are invented ones
    await page.setViewportSize({ width: 1600, height: 1000 })
    await connection('wireguard', is.branch)
    await put(page, 'Remote networks', is.branchNet)
    await put(page, 'Listen on', 'Internet (Address)')
    await shot('wireguard-waits')
    await save(page)
    await on(is.branch)
    await expect(row(page, is.branch).first()).toContainText(t('Public key of this end'))
    await shot('wireguard-key', row(page, is.branch).first())
    await connection('wireguard', is.main)
    await put(page, 'Remote gateway', is.mainHost)
    await put(page, 'Remote networks', is.mainNet)
    await dialog(page).getByLabel(t('Public key of the other end')).fill('xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=')
    await shot('wireguard-connects')
    await save(page)
    await up('wireguard')
    await remove('/site-to-site/wireguard', is.branch, true)
    await remove('/site-to-site/wireguard', is.main)
    language.texts = null
  })

// the steps of docs/office-firewall.md: the forms, of which none is saved
for (const [lang, texts, is] of [
  ['en', null, english],
  ['pt-BR', ptBR, portuguese],
])
  test(`office ${lang}`, async ({ page }) => {
    language.texts = texts
    await page.addInitScript((l) => localStorage.setItem('brickgate.lang', l), lang)
    await page.setViewportSize({ width: 1400, height: 900 })
    const open = async (path, create) => {
      await page.goto(path)
      await page.getByRole('button', { name: t(create) + '…' }).click()
    }
    const shot = async (name, what = dialog(page)) => {
      await page.mouse.move(0, 0)
      await what.screenshot({ path: `${process.env.SCREENS}${is.folder}/office-${name}.png`, animations: 'disabled' })
    }
    const fill = (label, value) => dialog(page).getByLabel(t(label), { exact: true }).fill(value)

    await open('/interfaces/interfaces', 'New interface')
    await fill('Name', is.guests)
    await fill('Network card', 'eth1')
    await fill('VLAN tag', '20')
    await fill('IPv4 address', '10.0.20.1/24')
    await shot('interface')

    await open('/services/dhcp', 'New DHCP server')
    await fill('Name', 'LAN')
    await put(page, 'Interface', 'LAN')
    await fill('First address', '10.0.0.100')
    await fill('Last address', '10.0.0.199')
    await shot('dhcp')

    await open('/protection/nat/masquerading', 'New masquerading rule')
    await put(page, 'Network', 'LAN (Network)')
    await put(page, 'Interface', 'Internet')
    await shot('masquerading')

    await open('/protection/firewall/rules', 'New rule')
    await put(page, 'Sources', 'LAN (Network)')
    await put(page, 'Services', 'Web surfing')
    await put(page, 'Destinations', 'Internet')
    await shot('rule')
    language.texts = null
  })

// the steps of docs/{connection-limits,prometheus,remote-log}.md
for (const [lang, texts, is] of [
  ['en', null, { folder: '', comment: 'Remote desktop of the office' }],
  ['pt-BR', ptBR, { folder: '/pt-BR', comment: 'Área de trabalho remota do escritório' }],
])
  test(`limits, metrics and remote log ${lang}`, async ({ page }) => {
    language.texts = texts
    await page.addInitScript((l) => localStorage.setItem('brickgate.lang', l), lang)
    await page.setViewportSize({ width: 1400, height: 1150 })
    const shot = async (name, what = dialog(page)) => {
      await page.mouse.move(0, 0)
      await what.screenshot({ path: `${process.env.SCREENS}${is.folder}/${name}.png`, animations: 'disabled' })
    }
    const field = (label) => dialog(page).getByLabel(t(label), { exact: true })

    await page.goto('/protection/nat/rules')
    await page.getByRole('button', { name: t('New NAT rule') + '…' }).click()
    await put(page, 'For traffic from', 'Any')
    await put(page, 'Using service', 'RDP')
    await put(page, 'Going to', 'Internet (Address)')
    await put(page, 'Change the destination to', 'Servers host 000')
    await field('Automatic firewall rule').check()
    await field('Comment').fill(is.comment)
    await unfold(page)
    await field('New connections per minute from each source').fill('10')
    await dialog(page)
      .getByRole('button', { name: t('Save'), exact: true })
      .scrollIntoViewIfNeeded()
    await shot('limit-nat')
    await save(page)
    const line = row(page, is.comment)
    await expect(line).toContainText('10')
    await page.setViewportSize({ width: 1800, height: 1150 })
    await shot('limit-list', line)
    await action(page, line, 'Delete')
    await dialog(page)
      .getByRole('button', { name: t('Delete'), exact: true })
      .click()
    await expect(line).toHaveCount(0)

    await page.goto('/management/api')
    await page.getByRole('button', { name: t('New API token') }).click()
    await field('Name').fill('Prometheus')
    await field('Only from').fill('192.0.2.9')
    await shot('metrics-token')
    await page.route('**/api/tokens', (route) =>
      route.fulfill({
        json: [
          {
            id: 1,
            name: 'Prometheus',
            account_id: 1,
            enabled: true,
            change: false,
            networks: '192.0.2.9/32',
            until: '2027-12-28',
            used_at: Date.now() - 9000,
            used_from: '192.0.2.9',
          },
        ],
      }),
    )
    await page.setViewportSize({ width: 1400, height: 350 })
    await page.goto('/management/api')
    await expect(row(page, 'Prometheus')).toBeVisible()
    await shot('metrics-list', page.getByRole('main'))
    await page.unroute('**/api/tokens')

    // the form is not saved, and the state is an invented one
    let state = { sent: Date.now() - 2000 }
    await page.route('**/api/remote-log', (route) => route.fulfill({ json: state }))
    await page.setViewportSize({ width: 1400, height: 830 })
    await page.goto('/logs/remote')
    const box = page.getByRole('region', { name: t('Remote log') })
    await box.getByRole('switch').click()
    await box.getByLabel(t('Log server')).fill('log.example.com')
    await shot('remote-log', page.getByRole('main'))
    state = { sent: Date.now() - 6e5, waiting: Date.now() - 599e3, since: Date.now() - 6e5, problem: 'the log server does not answer' }
    await page.reload()
    const delivery = page.getByRole('region', { name: t('Delivery') })
    await expect(delivery.getByRole('alert')).toBeVisible()
    await shot('remote-log-waits', delivery)
    language.texts = null
  })
