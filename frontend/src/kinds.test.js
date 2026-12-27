import { expect, test } from 'vite-plus/test'
import { lang, serverText } from './i18n'
import { clean, kinds } from './kinds'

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
