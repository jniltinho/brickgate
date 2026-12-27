import { expect, test } from 'vite-plus/test'
import { config } from './api'
import { candidates, put } from './assets'
import { kinds } from './kinds'

test('a list grows without repeating, a single reference is replaced', () => {
  expect(put({ type: 'refs' }, ['a'], 'b')).toEqual(['a', 'b'])
  expect(put({ type: 'refs' }, ['a'], 'a')).toEqual(['a'])
  expect(put({ type: 'refs' }, undefined, 'a')).toEqual(['a'])
  expect(put({ type: 'ref' }, 'a', 'b')).toBe('b')
})

test('a field offers only what it can hold', () => {
  config.objects = [
    { id: 'pc', kind: 'host', name: 'PC' },
    { id: 'wan', kind: 'interface', name: 'WAN' },
    { id: 'web', kind: 'service', name: 'Web' },
  ]
  config.automatic = [
    { id: 'net:any', name: 'Any' },
    { id: 'wan:address', name: 'WAN (Address)' },
    { id: 'lan:address', name: 'LAN (Address)' },
  ]
  const field = (kind, key) => kinds[kind].fields.find((f) => f.key === key)
  const ids = (f, self, form) => candidates(f, self, form).map((o) => o.id)
  expect(ids(field('rule', 'sources'))).toEqual(['pc', 'net:any', 'wan:address', 'lan:address'])
  expect(ids(field('rule', 'services'))).toEqual(['web'])
  expect(ids(field('network_group', 'members'), 'pc')).toEqual(['net:any', 'wan:address', 'lan:address'])
  expect(ids(field('masquerading', 'address'), undefined, { interface: 'wan' })).toEqual(['wan:address'])
})
