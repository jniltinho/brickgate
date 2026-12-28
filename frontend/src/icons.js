// Which drawing an object has (ObjectIcon), and the families of its addresses.
const shapes = {
  host: 'host',
  network: 'network',
  range: 'range',
  dns_host: 'globe',
  dns_group: 'globe',
  network_group: 'folder',
  service: 'service',
  service_group: 'services',
  interface: 'card',
  time_period: 'clock',
  dhcp_server: 'card',
}
export const drawn = (kind) => kind in shapes
const family = (a) => (a?.mode ? a.mode : a)

export function iconOf(o, find) {
  const badge = (d, four = d?.ipv4 ?? d?.ipv4_from, six = d?.ipv6 ?? d?.ipv6_from) => (family(four) ? '4' : '') + (family(six) ? '6' : '')
  if (o.kind) {
    const has = ['host', 'network', 'range', 'interface'].includes(o.kind)
    return { shape: shapes[o.kind] || 'service', badge: has ? badge(o.data && modes(o.data)) : '' }
  }
  if (o.id.startsWith('account:')) return { shape: 'user', badge: '' }
  if (o.id.startsWith('net:')) return { shape: 'globe', badge: o.id.endsWith('ipv4') ? '4' : o.id.endsWith('ipv6') ? '6' : '' }
  // "<interface>:network", "<interface>:address" and "<interface>:address:<additional>"
  const [of, what, one] = o.id.split(':')
  const d = find(of)?.data
  const extra = one && d?.additional?.find((a) => a.id === one)
  const all = extra ? (extra.address.includes(':') ? '6' : '4') : badge(d && modes(d))
  return { shape: what === 'network' ? 'network' : 'card', badge: all }
}
// an interface has { mode } for each family; "" is off
const modes = (d) => (typeof d.ipv4 === 'object' || typeof d.ipv6 === 'object' ? { ipv4: d.ipv4?.mode, ipv6: d.ipv6?.mode } : d)
