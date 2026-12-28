import { beforeEach, expect, test } from 'vite-plus/test'
import { config } from './api'
import { offset } from './i18n'
import { daysOf, ruleOf, stepsOf } from './usage'

const flow = {
  client: { address: '10.0.0.5', name: '10.0.0.5', port: 40000 },
  server: { address: '2001:DB8::7', name: 'www.example.com', port: 8443 },
  protocol: 'tcp',
  application: 'TLS',
}
beforeEach(() => {
  config.objects = []
  config.predefined = [{ id: 'svc:https', kind: 'service', name: 'HTTPS', data: { protocol: 'tcp', destination: '443' } }]
})

test('a rule from a flow asks first for what has no definition', () => {
  expect(stepsOf(flow).map((s) => [s.key, s.object.name, s.object.data])).toEqual([
    ['source', '10.0.0.5', { ipv4: '10.0.0.5' }],
    ['destination', 'www.example.com', { ipv6: '2001:DB8::7' }],
    ['service', 'TLS 8443', { protocol: 'tcp', destination: '8443' }],
  ])
  config.objects = [
    { id: 'pc', kind: 'host', name: 'PC', data: { ipv4: '10.0.0.5' } },
    { id: 'www', kind: 'host', name: 'WWW', data: { ipv6: '2001:db8::7' } },
    { id: 'net', kind: 'network', name: 'N', data: { ipv4: '10.0.0.5' } },
  ]
  const known = { ...flow, server: { ...flow.server, port: 443 } }
  expect(stepsOf(known)).toEqual([])
  expect(ruleOf(known).data).toMatchObject({ sources: ['pc'], services: ['svc:https'], destinations: ['www'] })
  const ping = { ...known, protocol: 'icmp' }
  expect(stepsOf(ping)).toEqual([])
  expect(ruleOf(ping).data.services).toEqual([])
})

test('days are those of the firewall', () => {
  const now = Date.parse('2026-12-28T02:00:00Z')
  expect(daysOf('yesterday', 'America/Sao_Paulo', now)).toEqual(['2026-12-26', '2026-12-26'])
  expect(daysOf('week', 'UTC', now)).toEqual(['2026-12-22', '2026-12-28'])
  expect(daysOf('month', 'UTC', now)[0]).toBe('2026-11-28')
  expect(offset(now, 'Asia/Kolkata')).toBe(-330)
  expect(offset(now, 'America/Sao_Paulo')).toBe(180)
})
