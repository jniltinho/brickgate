import { test as base, expect } from '@playwright/test'

// Every test fails when the page reports an error, also one that nobody would see.
export const test = base.extend({
  page: async ({ page }, use) => {
    const errors = []
    page.on('pageerror', (e) => errors.push(e.message))
    page.on('console', (m) => {
      // the browser writes every refused request itself: those are part of some tests
      if (['error', 'warning'].includes(m.type()) && !m.text().startsWith('Failed to load resource')) errors.push(m.text())
    })
    await use(page)
    expect(errors).toEqual([])
  },
})
export { expect }

// the helpers below find the texts of the console in this language: null is English
export const language = { texts: null }
export function t(text, name = '') {
  if (language.texts && !language.texts[text]) throw new Error(`not translated: ${text}`)
  return (language.texts?.[text] ?? text).replace('{name}', name)
}

export const dialog = (page) => page.getByRole('dialog').last()
export const row = (page, text) => page.getByRole('row').filter({ hasText: text })
export const toast = (page, text) => expect(page.getByText(text).last()).toBeVisible()

export async function signIn(page, username = 'ana', password = process.env.PASSWORD) {
  await page.getByLabel('User name').fill(username)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
}

export async function action(page, line, name) {
  await line.getByRole('button', { name: t('Actions of {name}') }).click()
  await page.getByRole('menuitem', { name: t(name), exact: true }).click()
}

// what is seldom needed is folded
export const unfold = (page) =>
  dialog(page)
    .getByRole('button', { name: t('Advanced'), exact: true })
    .click()

export async function save(page) {
  const d = dialog(page)
  await d.getByRole('button', { name: t('Save'), exact: true }).click()
  await expect(d).toBeHidden()
}

// a change of an interface may need its confirmation
export async function keep(page) {
  const button = page.getByRole('button', { name: t('Keep the change') })
  await button.click()
  await expect(button).toBeHidden()
}

// put adds an object to a field by its name, with the keyboard
export async function put(page, label, name) {
  const field = dialog(page).getByLabel(t(label), { exact: true })
  await field.fill(name)
  await field.press('Enter')
  await expect(dialog(page).getByRole('button', { name: t('Remove {name}', name), exact: true })).toBeVisible()
}

export const pages = [
  '/support/capture',
  '/services/dns',
  '/services/dns-routes',
  '/services/dhcp',
  '/services/leases',
  '/services/ntp',
  '/',
  '/management/system',
  '/management/hostname',
  '/management/time',
  '/management/console',
  '/management/shell',
  '/management/notifications',
  '/management/notifications/told',
  '/management/updates',
  '/management/changelog',
  '/management/access-log',
  '/management/backups',
  '/management/import',
  '/management/certificate',
  '/management/api',
  '/definitions',
  '/definitions/users',
  '/definitions/networks',
  '/definitions/services',
  '/definitions/time-periods',
  '/interfaces/interfaces',
  '/interfaces/hardware',
  '/interfaces/routes',
  '/interfaces/uplinks',
  '/protection/firewall/rules',
  '/protection/firewall/icmp',
  '/protection/firewall/advanced',
  '/protection/nat/masquerading',
  '/protection/nat/rules',
  '/protection/ips',
  '/protection/ips/patterns',
  '/protection/ips/changed',
  '/protection/ips/exceptions',
  '/protection/ips/events',
  '/site-to-site/ipsec',
  '/site-to-site/openvpn',
  '/site-to-site/wireguard',
  '/remote-access/profiles',
  '/remote-access/connections',
  '/remote-access/settings',
  '/remote-access/wireguard',
  '/remote-access/wireguard-settings',
  '/logs/firewall/live',
  '/logs/firewall/search',
  '/logs/remote',
  '/reporting/usage',
  '/reporting/usage-flows',
  '/reporting/usage-host',
  '/reporting/usage-history',
  '/reporting/usage-settings',
]
