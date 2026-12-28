import { expect, test } from 'vite-plus/test'
import { allGroups, csv, groupOf } from './utm'

test('the report is safe to open in a spreadsheet', () => {
  expect(csv([['a "b"', '=1+1', -5, null]])).toBe('\ufeff"a ""b""";"\'=1+1";"\'-5";""\r\n')
})

test('every kind of the UTM has a group', () => {
  for (const kind of [
    'network/host',
    'service/tcp',
    'time/single',
    'interface/vlan',
    'route/static',
    'packetfilter/masq',
    'packetfilter/packetfilter',
  ])
    expect(allGroups).toContain(groupOf(kind))
})
