import { expect, test } from 'vite-plus/test'
import { iconOf } from './icons'

const list = { lan: { data: { ipv4: { mode: 'static' }, ipv6: { mode: 'auto' }, additional: [{ id: 'x', address: '2001:db8::2/64' }] } } }
const find = (id) => list[id]

test.each([
  [{ id: 'a', kind: 'host', data: { ipv4: '192.0.2.1' } }, 'host', '4'],
  [{ id: 'a', kind: 'network', data: { ipv4: '192.0.2.0/24', ipv6: '2001:db8::/64' } }, 'network', '46'],
  [{ id: 'a', kind: 'range', data: { ipv6_from: '2001:db8::1' } }, 'range', '6'],
  [{ id: 'a', kind: 'interface', data: { ipv4: { mode: 'dhcp' }, ipv6: { mode: '' } } }, 'card', '4'],
  [{ id: 'a', kind: 'network_group', data: { members: [] } }, 'folder', ''],
  [{ id: 'a', kind: 'time_period', data: { type: 'single' } }, 'clock', ''],
  [{ id: 'lan:network' }, 'network', '46'],
  [{ id: 'lan:address' }, 'card', '46'],
  [{ id: 'lan:address:x' }, 'card', '6'],
  [{ id: 'account:3' }, 'user', ''],
  [{ id: 'net:any' }, 'globe', ''],
])('the icon of %o', (o, shape, badge) => expect(iconOf(o, find)).toEqual({ shape, badge }))
