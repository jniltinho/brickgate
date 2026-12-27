// What the forms and lists know of each kind of object. The server validates; this only describes.
import { nameOf } from './api'

const binding = { key: 'interface', label: 'Interface', type: 'ref', of: 'interface', hint: 'Matches only packets of this interface' }
const ports = ['tcp', 'udp', 'tcp_udp']
const icmp = ['icmp', 'icmpv6']

export const kinds = {
  host: {
    label: 'Host',
    fields: [
      { key: 'ipv4', label: 'IPv4 address', type: 'text', example: '192.0.2.10' },
      { key: 'ipv6', label: 'IPv6 address', type: 'text', example: '2001:db8::10' },
      binding,
    ],
    summary: (d) => [d.ipv4, d.ipv6],
  },
  network: {
    label: 'Network',
    fields: [
      { key: 'ipv4', label: 'IPv4 network', type: 'text', example: '192.0.2.0/24' },
      { key: 'ipv6', label: 'IPv6 network', type: 'text', example: '2001:db8::/64' },
      binding,
    ],
    summary: (d) => [d.ipv4, d.ipv6],
  },
  range: {
    label: 'Range',
    fields: [
      { key: 'ipv4_from', label: 'First IPv4 address', type: 'text', example: '192.0.2.10' },
      { key: 'ipv4_to', label: 'Last IPv4 address', type: 'text', example: '192.0.2.99' },
      { key: 'ipv6_from', label: 'First IPv6 address', type: 'text' },
      { key: 'ipv6_to', label: 'Last IPv6 address', type: 'text' },
      binding,
    ],
    summary: (d) => [d.ipv4_from && `${d.ipv4_from} – ${d.ipv4_to}`, d.ipv6_from && `${d.ipv6_from} – ${d.ipv6_to}`],
  },
  dns_host: {
    label: 'DNS host',
    fields: [{ key: 'hostname', label: 'Host name', type: 'text', example: 'www.example.com' }, binding],
    summary: (d) => [d.hostname],
  },
  dns_group: {
    label: 'DNS group',
    fields: [{ key: 'hostname', label: 'Host name', type: 'text', example: 'cdn.example.com' }, binding],
    summary: (d) => [d.hostname],
  },
  network_group: {
    label: 'Network group',
    fields: [{ key: 'members', label: 'Members', type: 'refs', of: 'network' }],
    summary: (d) => (d.members || []).map(nameOf),
  },
  service: {
    label: 'Service',
    fields: [
      {
        key: 'protocol',
        label: 'Protocol',
        type: 'select',
        options: [
          ['tcp', 'TCP'],
          ['udp', 'UDP'],
          ['tcp_udp', 'TCP/UDP'],
          ['icmp', 'ICMP'],
          ['icmpv6', 'ICMPv6'],
          ['ip', 'IP protocol'],
        ],
      },
      { key: 'destination', label: 'Destination port', type: 'text', example: '443, 8000:8010', when: (d) => ports.includes(d.protocol) },
      { key: 'source', label: 'Source port', type: 'text', when: (d) => ports.includes(d.protocol) },
      { key: 'type', label: 'ICMP type', type: 'number', when: (d) => icmp.includes(d.protocol) },
      { key: 'code', label: 'ICMP code', type: 'number', when: (d) => icmp.includes(d.protocol) },
      { key: 'number', label: 'Protocol number', type: 'number', when: (d) => d.protocol === 'ip' },
    ],
    summary: (d) => [
      { tcp: 'TCP', udp: 'UDP', tcp_udp: 'TCP/UDP', icmp: 'ICMP', icmpv6: 'ICMPv6', ip: 'IP', any: 'Any' }[d.protocol] +
        (d.destination ? ` ${d.destination}` : '') +
        (d.source ? ` ← ${d.source}` : '') +
        (d.type != null ? ` ${d.type}${d.code != null ? '/' + d.code : ''}` : '') +
        (d.number ? ` ${d.number}` : ''),
    ],
  },
  service_group: {
    label: 'Service group',
    fields: [{ key: 'members', label: 'Members', type: 'refs', of: 'service' }],
    summary: (d) => (d.members || []).map(nameOf),
  },
}

export const classes = {
  network: ['host', 'network', 'range', 'dns_host', 'dns_group', 'network_group'],
  service: ['service', 'service_group'],
  interface: ['interface'],
}

// clean gives the data the server accepts: nothing empty, and nothing of a field that the form does not show.
export function clean(kind, data) {
  const out = {}
  for (const f of kinds[kind].fields) {
    const v = typeof data[f.key] === 'string' ? data[f.key].trim() : data[f.key]
    if ((!f.when || f.when(data)) && v !== '' && v != null) out[f.key] = v
  }
  return out
}
