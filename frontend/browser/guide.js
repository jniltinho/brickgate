// Follows docs/site-to-site-wireguard.md as it is written, in the consoles of two real firewalls. TestGuide of internal/lab
// starts it. The numbers are those of the guide.
import { execFileSync } from 'node:child_process'
import { action, dialog, expect, keep, put, row, save, signIn, test, toast } from './console.js'

const run = (machine, script) =>
  execFileSync('ssh', ['-q', '-F', process.env.SSH, machine, 'sudo sh -s'], { input: script, encoding: 'utf8' }).trim()
const get = (address) => `curl -s -m 2 http://${address}/ || echo none`
// each web server says its name and who asked, so a translated address is seen
const fromOffice = () => run('lan', get('10.9.0.2'))
const fromBranch = () => run('wan', `ip netns exec pc sh -c '${get('10.0.0.2')}'`)

test('two offices are joined with WireGuard as the guide says', async ({ browser }) => {
  test.setTimeout(300_000)
  const open = async (console) => {
    const context = await browser.newContext({ baseURL: console, permissions: ['clipboard-read', 'clipboard-write'] })
    const page = await context.newPage()
    await page.goto('/definitions/networks')
    await signIn(page)
    await expect(page.getByRole('button', { name: 'New network definition…' })).toBeVisible()
    return page
  }
  const head = await open(process.env.CONSOLE)
  const branch = await open(process.env.BRANCH)

  // 1. Name the other end
  const define = async (page, type, name, address) => {
    await page.goto('/definitions/networks')
    await page.getByRole('button', { name: 'New network definition…' }).click()
    await dialog(page).getByLabel('Type').selectOption(type)
    await dialog(page).getByLabel('Name', { exact: true }).fill(name)
    await dialog(page)
      .getByLabel(type === 'host' ? 'IPv4 address' : 'IPv4 network')
      .fill(address)
    await save(page)
  }
  await define(head, 'network', 'Branch office', '10.9.0.0/24')
  await define(branch, 'network', 'Head office', '10.0.0.0/24')
  await define(branch, 'host', 'Head office firewall', '203.0.113.1')

  // 2 and 3. Both ends, each turned on in the list
  const connect = async (page, name, fields) => {
    await page.goto('/site-to-site/wireguard')
    await page.getByRole('button', { name: 'New connection' }).click()
    await dialog(page).getByLabel('Name', { exact: true }).fill(name)
    for (const [label, value] of fields) {
      if (label.startsWith('Port')) await dialog(page).getByLabel(label, { exact: true }).fill(value)
      else await put(page, label, value)
    }
    await save(page)
    await expect(row(page, name).getByRole('switch')).not.toBeChecked()
    await row(page, name).getByRole('switch').click()
    await keep(page)
    await expect(row(page, name)).toContainText('Waits for the file or key')
  }
  await connect(head, 'Branch', [
    ['Remote networks', 'Branch office'],
    ['Listen on', 'Internet (Address)'],
    ['Port', '51821'],
    ['Local networks', 'LAN (Network)'],
  ])
  await connect(branch, 'Headquarters', [
    ['Remote gateway', 'Head office firewall'],
    ['Port of the gateway', '51821'],
    ['Remote networks', 'Head office'],
    ['Local networks', 'LAN (Network)'],
  ])
  expect([fromOffice(), fromBranch()]).toEqual(['none', 'none'])

  // 4 and 5. The two public keys
  const copy = async (page, name) => {
    await page.bringToFront()
    await row(page, name).getByRole('button', { name: 'Copy the public key' }).click()
    await toast(page, 'The public key was copied')
    return page.evaluate(() => navigator.clipboard.readText())
  }
  const change = async (page, name, how) => {
    await action(page, row(page, name), 'Edit')
    await how(dialog(page))
    await save(page)
    await keep(page)
  }
  const paste = (key) => (form) => form.getByLabel('Public key of the other end').fill(key)
  const keyOfBranch = await copy(branch, 'Headquarters')
  const keyOfHead = await copy(head, 'Branch')
  await change(head, 'Branch', paste(keyOfBranch))
  await change(branch, 'Headquarters', paste(keyOfHead))
  for (const [page, name] of [
    [head, 'Branch'],
    [branch, 'Headquarters'],
  ])
    await expect(row(page, name)).toContainText('Up', { timeout: 40_000 })

  // 7. Try it
  await expect.poll(() => [fromOffice(), fromBranch()], { timeout: 30_000 }).toEqual(['branch 10.0.0.2', 'lan 10.9.0.2'])
  expect(run('lan', get('203.0.113.2'))).toBe('wan 203.0.113.1') // the Internet still goes out by the provider of the office

  // 6. Without the automatic rule only what the rules of both firewalls allow
  const automatic = (form) => form.getByLabel('Automatic firewall rule').click()
  await change(head, 'Branch', automatic)
  await change(branch, 'Headquarters', automatic)
  await expect.poll(() => [fromOffice(), fromBranch()], { timeout: 30_000 }).toEqual(['none', 'none'])
  const allow = async (page, source, destination) => {
    await page.goto('/protection/firewall/rules')
    await page.getByRole('button', { name: 'New rule…' }).click()
    await put(page, 'Sources', source)
    await put(page, 'Services', 'HTTP')
    await put(page, 'Destinations', destination)
    await save(page)
    // a new rule is off until it is turned on
    await row(page, source).filter({ hasText: destination }).last().getByRole('switch').click()
    await expect(row(page, source).filter({ hasText: destination }).last().getByRole('switch')).toBeChecked()
  }
  await allow(branch, 'LAN (Network)', 'Head office')
  expect(fromBranch()).toBe('none') // one firewall is not enough
  await allow(head, 'Branch office', 'LAN (Network)')
  await expect.poll(() => [fromOffice(), fromBranch()], { timeout: 30_000 }).toEqual(['none', 'lan 10.9.0.2'])
})
