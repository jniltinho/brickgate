import { expect, test } from 'vite-plus/test'
import { lang, serverText } from './i18n'
import { clean, kinds, toForm } from './kinds'

test('a form sends only what it shows', () => {
  expect(clean('service', { protocol: 'icmp', destination: '80', type: 0, code: '' })).toEqual({ protocol: 'icmp', type: 0 })
  expect(clean('host', { ipv4: ' 192.0.2.1 ', ipv6: '' })).toEqual({ ipv4: '192.0.2.1' })
  expect(kinds.service.summary({ protocol: 'tcp', destination: '8000:8010' })).toEqual(['TCP 8000:8010'])
})

test('messages of the server are translated with their values', () => {
  lang.value = 'pt-BR'
  expect(serverText('the group "A (b)" is empty')).toBe('o grupo "A (b)" está vazio')
  expect(serverText('something new')).toBe('something new')
})

test('an interface survives its form, whose fields are flat', () => {
  const data = {
    device: 'eth0',
    vlan: 10,
    ipv4: { mode: 'static', address: '192.0.2.1/24', gateway: '192.0.2.254' },
    additional: [{ id: 'web', name: 'Web', address: '192.0.2.2/24' }],
  }
  const form = toForm('interface', { ...data, ipv6: { address: '', gateway: '' } })
  expect(clean('interface', form)).toEqual(data)
  expect(form['ipv6.mode']).toBe('') // the choice "Off", not an empty box
  // the address of the mode that was left is not sent
  expect(clean('interface', { ...form, 'ipv4.mode': 'dhcp', 'ipv4.default_route': true }).ipv4).toEqual({
    mode: 'dhcp',
    default_route: true,
  })
  expect(clean('interface', toForm('interface'))).toEqual({ ipv4: { mode: 'static' } })
})

test('a limit is sent only where it counts', () => {
  expect(clean('rule', { action: 'allow', limit: 10 })).toEqual({ action: 'allow', limit: 10 })
  expect(clean('rule', { action: 'drop', limit: 10 })).toEqual({ action: 'drop' })
  expect(clean('nat', { type: 'dnat', auto_rule: true, limit: 10 })).toEqual({ type: 'dnat', auto_rule: true, limit: 10 })
  expect(clean('nat', { type: 'dnat', auto_rule: false, limit: 10 })).toEqual({ type: 'dnat', auto_rule: false })
  expect(clean('nat', { type: 'snat', auto_rule: true, limit: 10 })).toEqual({ type: 'snat', auto_rule: true })
})

test('a translation sends only what its type uses', () => {
  const form = { type: 'snat', source: 'a', service: 'b', destination: 'c', new_source: 'd', new_destination: 'e', new_service: 'f' }
  expect(clean('nat', form)).toEqual({ type: 'snat', source: 'a', service: 'b', destination: 'c', new_source: 'd' })
})
