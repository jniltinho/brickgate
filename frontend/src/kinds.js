// What the forms and lists know of each kind of object. The server validates; this only describes.
import { byId, config, nameOf } from './api'
import { languages, t } from './i18n'
import { countryName } from './countries'
import { cards, linkOf } from './links'
import { describe } from './periods'

const binding = {
  key: 'interface',
  label: 'Interface',
  type: 'ref',
  of: 'interface',
  hint: 'Matches only packets of this interface',
  section: 'Advanced',
}
const ports = ['tcp', 'udp', 'tcp_udp']
const icmp = ['icmp', 'icmpv6']
const group = (kind) => ({
  key: 'group',
  label: 'Group',
  type: 'text',
  suggest: () => [...new Set(config.objects.filter((o) => o.kind === kind).map((o) => o.data.group))].filter(Boolean),
  hint: 'Optional: a name to filter the list by',
})
const log = {
  key: 'log',
  label: 'Log the connections',
  type: 'checkbox',
  section: 'Advanced',
  hint: 'What a limit drops is logged also when this is off',
}
const limit = (hint, when) => ({
  key: 'limit',
  label: 'New connections per minute from each source',
  type: 'number',
  section: 'Advanced',
  hint,
  when,
})
const ciphers = [
  ['aes256gcm16', 'AES-256-GCM'],
  ['aes128gcm16', 'AES-128-GCM'],
  ['chacha20poly1305', 'ChaCha20-Poly1305'],
  ['aes256', 'AES-256'],
  ['aes192', 'AES-192'],
  ['aes128', 'AES-128'],
]
const integrities = [
  ['sha512', 'SHA-512'],
  ['sha384', 'SHA-384'],
  ['sha256', 'SHA-256'],
  ['sha1', 'SHA-1'],
]
const groups = [
  ['x25519', '31 (X25519)'],
  ['ecp521', '21 (ECP-521)'],
  ['ecp384', '20 (ECP-384)'],
  ['ecp256', '19 (ECP-256)'],
  ['modp4096', '16 (MODP-4096)'],
  ['modp3072', '15 (MODP-3072)'],
  ['modp2048', '14 (MODP-2048)'],
  ['modp1536', '5 (MODP-1536)'],
  ['modp1024', '2 (MODP-1024)'],
]
// the acknowledgement is asked when a chosen definition, or a member of it, is everybody
const everybody = (id) => ['net:any', 'net:internet'].includes(id) || !!byId(id)?.data?.members?.some(everybody)
const open = (d) => !!d.allow_any || !!d.networks?.some(everybody)
const everyone = 'I know that the whole Internet can try passwords here'
const custom = (d) => d.policy === 'custom'
const toDestination = (d) => ['dnat', 'full'].includes(d.type)

// addressing is how an interface gets its address of one family; its keys are inside an object ("ipv4.mode").
const addressing = (key, family, address, gateway, modes) => [
  { key: `${key}.mode`, label: family, type: 'select', options: [...modes, ['', 'Off']] },
  { key: `${key}.address`, label: `${family} address`, type: 'text', example: address, when: (d) => d[`${key}.mode`] === 'static' },
  {
    key: `${key}.gateway`,
    label: `${family} default gateway`,
    type: 'text',
    example: gateway,
    hint: 'Only on the interface that leads to the Internet',
    when: (d) => d[`${key}.mode`] === 'static',
  },
  {
    key: `${key}.default_route`,
    label: `${family} default gateway`,
    type: 'checkbox',
    hint: 'Use the gateway that the network offers',
    when: (d) => !['static', '', undefined].includes(d[`${key}.mode`]),
  },
]

const names = (ids) => [ids || []].flat().map(nameOf)
const option = (kind, key, value) => t(kinds[kind].fields.find((f) => f.key === key).options.find((o) => o[0] === value)?.[1] || value)
const gateways = (d) => (d.ipv4.default_route || d.ipv6.default_route ? linkOf(d)?.gateways || [] : [])
const received = (d, of) => (linkOf(d)?.addresses || []).filter((x) => of(x) && !x.startsWith('fe80'))
const address = (d, a, of) => [
  { static: a.address, dhcp: 'DHCP', auto: t('Router advertisement') }[a.mode],
  ...(['dhcp', 'auto'].includes(a.mode) ? received(d, of) : []),
  ...(d.additional || []).filter((x) => of(x.address)).map((x) => `${x.address} (${x.name})`),
]

export const kinds = {
  host: {
    label: 'Host',
    fields: [
      { key: 'ipv4', label: 'IPv4 address', type: 'text', example: '192.0.2.10' },
      { key: 'ipv6', label: 'IPv6 address', type: 'text', example: '2001:db8::10' },
      binding,
      {
        key: 'dhcp',
        label: 'DHCP server',
        type: 'ref',
        of: 'dhcp',
        section: 'DHCP and DNS',
        hint: 'It always gives the IPv4 address above to this host',
      },
      {
        key: 'macs',
        label: 'MAC addresses',
        type: 'list',
        section: 'DHCP and DNS',
        example: '00:1a:2b:3c:4d:5e',
        fix: (v) => v.toLowerCase().replaceAll('-', ':'),
        hint: 'Of the network cards of the host',
      },
      {
        key: 'names',
        label: 'DNS names',
        type: 'list',
        section: 'DHCP and DNS',
        example: 'printer.example.com',
        hint: 'The resolver of the firewall answers them with the addresses above',
      },
      {
        key: 'reverse',
        label: 'Reverse DNS',
        type: 'checkbox',
        section: 'DHCP and DNS',
        hint: 'The addresses are answered with the first name',
      },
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
  address_list: {
    label: 'Address list',
    defaults: { hours: 24 },
    fields: [
      {
        key: 'country',
        label: 'Country',
        type: 'country',
        hint: 'The networks that were given out to this country, by the registries. Empty: a list of your own',
      },
      {
        key: 'url',
        label: 'Address of the list',
        type: 'text',
        example: 'https://example.com/blocklist.txt',
        hint: 'A text with an address or network in each line. Empty: type them below',
        when: (d) => !d.country,
      },
      { key: 'hours', label: 'Fetch every (hours)', type: 'number', when: (d) => d.url || d.country },
      { key: 'networks', label: 'Networks', type: 'lines', example: '198.51.100.0/24\n2001:db8::/32', when: (d) => !d.url && !d.country },
    ],
    summary: (d) => [
      d.url ||
        countryName(d.country?.toUpperCase()) ||
        (d.networks || []).slice(0, 5).join(', ') + (d.networks?.length > 5 ? ` … (${d.networks.length})` : ''),
    ],
  },
  network_group: {
    label: 'Network group',
    fields: [{ key: 'members', label: 'Members', type: 'refs', of: 'network' }],
    summary: (d) => (d.members || []).map(nameOf),
  },
  service: {
    label: 'Service',
    defaults: { protocol: 'tcp' },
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
      { key: 'source', label: 'Source port', type: 'text', section: 'Advanced', when: (d) => ports.includes(d.protocol) },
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

  // What follows has a list of its own (ListPage): columns are its cells, one line for each value.
  interface: {
    label: 'Interface',
    create: 'New interface',
    defaults: { 'ipv4.mode': 'static', 'ipv6.mode': '' },
    fields: [
      { key: 'device', label: 'Network card', type: 'text', example: 'eth0', suggest: () => cards().map((c) => c.name) },
      { key: 'vlan', label: 'VLAN tag', type: 'number', hint: 'Empty: the card itself, without a tag' },
      ...addressing('ipv4', 'IPv4', '192.0.2.1/24', '192.0.2.254', [
        ['static', 'Static'],
        ['dhcp', 'DHCP'],
      ]),
      ...addressing('ipv6', 'IPv6', '2001:db8::1/64', 'fe80::1', [
        ['static', 'Static'],
        ['auto', 'Router advertisement'],
        ['dhcp', 'DHCPv6'],
      ]),
      { key: 'additional', label: 'Additional addresses', type: 'addresses', section: 'Advanced' },
      {
        key: 'advertise',
        label: 'Advertise the IPv6 network',
        section: 'Advanced',
        type: 'checkbox',
        hint: 'Its hosts configure themselves; the network must be a /64',
        when: (d) => d['ipv6.mode'] === 'static',
      },
      {
        key: 'advertise_dns',
        label: 'Advertised name servers',
        type: 'list',
        section: 'Advanced',
        when: (d) => d['ipv6.mode'] === 'static' && d.advertise,
      },
      { key: 'mtu', label: 'MTU', type: 'number', section: 'Advanced', example: '1500' },
    ],
    columns: [
      { label: 'State', state: true },
      { label: 'Network card', show: (d) => [d.device + (d.vlan ? ` (VLAN ${d.vlan})` : ''), d.mtu && `MTU ${d.mtu}`] },
      { label: 'IPv4', show: (d) => address(d, d.ipv4, (a) => !a.includes(':')) },
      { label: 'IPv6', show: (d) => address(d, d.ipv6, (a) => a.includes(':')) },
      {
        label: 'Default gateway',
        show: (d) => [d.ipv4, d.ipv6].map((a) => a.gateway || (a.default_route && t('From the network'))).concat(gateways(d)),
      },
    ],
  },
  route: {
    label: 'Route',
    create: 'New static route',
    nameless: true,
    defaults: { type: 'gateway' },
    fields: [
      {
        key: 'type',
        label: 'Type',
        type: 'select',
        options: [
          ['gateway', 'Through a gateway'],
          ['interface', 'Through an interface'],
          ['blackhole', 'To nowhere (blackhole)'],
        ],
      },
      { key: 'network', label: 'Network', type: 'ref', of: 'network' },
      { key: 'gateway', label: 'Gateway', type: 'ref', of: 'network', when: (d) => d.type === 'gateway' },
      { key: 'interface', label: 'Interface', type: 'ref', of: 'interface', when: (d) => d.type === 'interface' },
      {
        key: 'metric',
        label: 'Metric',
        type: 'number',
        section: 'Advanced',
        hint: 'Of two routes to one network, the lowest metric is used',
      },
    ],
    columns: [
      { label: 'Network', show: (d) => names(d.network) },
      { label: 'Type', show: (d) => [option('route', 'type', d.type)] },
      { label: 'Through', show: (d) => names(d.gateway || d.interface) },
      { label: 'Metric', show: (d) => [d.metric] },
    ],
  },
  rule: {
    label: 'Rule',
    create: 'New rule',
    nameless: true,
    ordered: true,
    defaults: { action: 'allow' },
    fields: [
      group('rule'),
      { key: 'sources', label: 'Sources', type: 'refs', of: 'network' },
      { key: 'services', label: 'Services', type: 'refs', of: 'service' },
      { key: 'destinations', label: 'Destinations', type: 'refs', of: 'network' },
      {
        key: 'action',
        label: 'Action',
        type: 'select',
        options: [
          ['allow', 'Allow'],
          ['drop', 'Drop'],
          ['reject', 'Reject'],
        ],
      },
      log,
      {
        key: 'period',
        label: 'Time period',
        type: 'ref',
        of: 'time',
        hint: 'Empty: always. Connections that are open when it ends go on; only new ones are refused.',
        section: 'Advanced',
      },
      limit(
        'Empty: no limit. Counts an IPv4 address or an IPv6 /64 network, and only TCP. What the automatic rule of a NAT or a service of the firewall allows before is not counted.',
        (d) => d.action === 'allow',
      ),
    ],
    columns: [
      {
        label: 'Traffic',
        flow: (d) => ({ from: d.sources, via: d.services, to: d.destinations, action: d.action }),
      },
    ],
  },
  ips_exception: {
    label: 'Exception',
    create: 'New exception',
    about: 'Connections that are opened from a source to a service of a destination are not inspected, in both directions.',
    nameless: true,
    fields: [
      { key: 'sources', label: 'Sources', type: 'refs', of: 'network' },
      { key: 'services', label: 'Services', type: 'refs', of: 'service' },
      {
        key: 'destinations',
        label: 'Destinations',
        type: 'refs',
        of: 'network',
        hint: 'Behind a port forwarding: the server itself, not the address outside',
      },
    ],
    columns: [{ label: 'Traffic', flow: (d) => ({ from: d.sources, via: d.services, to: d.destinations }) }],
  },
  time_period: {
    label: 'Time period',
    create: 'New time period',
    defaults: { type: 'recurring' },
    fields: [
      {
        key: 'type',
        label: 'Type',
        type: 'select',
        options: [
          ['recurring', 'Recurring event'],
          ['single', 'Single event'],
        ],
      },
      { key: 'weekdays', label: 'Days', type: 'weekdays', when: (d) => d.type === 'recurring' },
      { key: 'from', label: 'Start time', type: 'time', when: (d) => d.type === 'recurring' },
      {
        key: 'to',
        label: 'End time',
        type: 'time',
        hint: 'In the time zone of the firewall: {zone}. An end that is not after the start is on the next day.',
        when: (d) => d.type === 'recurring',
      },
      { key: 'start', label: 'Start', type: 'datetime-local', when: (d) => d.type === 'single' },
      {
        key: 'end',
        label: 'End',
        type: 'datetime-local',
        hint: 'In the time zone of the firewall: {zone}',
        when: (d) => d.type === 'single',
      },
    ],
    summary: (d) => [describe(d)],
  },
  masquerading: {
    label: 'Masquerading rule',
    create: 'New masquerading rule',
    nameless: true,
    ordered: true,
    defaults: { ipv4: true },
    fields: [
      { key: 'network', label: 'Network', type: 'ref', of: 'network' },
      { key: 'interface', label: 'Interface', type: 'ref', of: 'interface', hint: 'The one that the connections leave through' },
      {
        key: 'address',
        label: 'Use address',
        type: 'ref',
        of: 'network',
        only: (o, d) => o.id.startsWith(`${d.interface}:address`),
        hint: 'Empty: the primary address of the interface',
        when: (d) => d.interface,
      },
      { key: 'ipv4', label: 'IPv4', type: 'checkbox' },
      { key: 'ipv6', label: 'IPv6', type: 'checkbox', hint: 'IPv6 networks rarely need it' },
    ],
    columns: [
      { label: 'Traffic', flow: (d) => ({ from: [d.network], to: [d.address || d.interface] }) },
      { label: 'Families', show: (d) => [[d.ipv4 && 'IPv4', d.ipv6 && 'IPv6'].filter(Boolean).join(', ')] },
    ],
  },
  nat: {
    label: 'NAT rule',
    create: 'New NAT rule',
    nameless: true,
    ordered: true,
    defaults: { type: 'dnat' },
    fields: [
      group('nat'),
      {
        key: 'type',
        label: 'Type',
        type: 'select',
        options: [
          ['dnat', 'DNAT (destination)'],
          ['snat', 'SNAT (source)'],
          ['full', 'Full NAT (source and destination)'],
          ['map_destination', '1:1 NAT (destination network)'],
          ['map_source', '1:1 NAT (source network)'],
          ['none', 'No NAT (exception)'],
        ],
      },
      { key: 'source', part: 'Matching condition', label: 'For traffic from', type: 'ref', of: 'network' },
      { key: 'service', part: 'Matching condition', label: 'Using service', type: 'ref', of: 'service' },
      { key: 'destination', part: 'Matching condition', label: 'Going to', type: 'ref', of: 'network' },
      {
        key: 'new_destination',
        part: 'Action',
        label: 'Change the destination to',
        type: 'ref',
        of: 'network',
        hint: 'Firewall rules see this address, not the original one',
        when: (d) => toDestination(d),
      },
      {
        key: 'new_service',
        part: 'Action',
        label: 'And the service to',
        type: 'ref',
        of: 'service',
        hint: 'Empty: the service stays',
        when: (d) => toDestination(d),
      },
      {
        key: 'new_source',
        part: 'Action',
        label: 'Change the source to',
        type: 'ref',
        of: 'network',
        when: (d) => ['snat', 'full'].includes(d.type),
      },
      { key: 'map_to', part: 'Action', label: 'Map to', type: 'ref', of: 'network', when: (d) => d.type?.startsWith('map_') },
      {
        key: 'auto_rule',
        label: 'Automatic firewall rule',
        type: 'checkbox',
        hint: 'Allows the traffic of this translation, and nothing else',
        when: (d) => d.type !== 'none',
      },
      log,
      limit(
        'Empty: no limit. Counts an IPv4 address or an IPv6 /64 network, and only TCP. To exempt an office, put a NAT rule for it above, without a limit.',
        (d) => d.auto_rule && (toDestination(d) || d.type === 'map_destination'),
      ),
    ],
    columns: [
      { label: 'Type', show: (d) => [option('nat', 'type', d.type)] },
      { label: 'Traffic', flow: (d) => ({ from: [d.source], via: [d.service], to: [d.destination] }) },
      {
        label: 'Translation',
        show: (d) => [
          d.new_source && t('Source: {name}', { name: nameOf(d.new_source) }),
          d.new_destination && t('Destination: {name}', { name: nameOf(d.new_destination) }),
          d.new_service && t('Service: {name}', { name: nameOf(d.new_service) }),
          d.map_to && t('Map to: {name}', { name: nameOf(d.map_to) }),
          d.auto_rule && t('Automatic firewall rule'),
        ],
        wide: true,
      },
    ],
  },
  vpn_profile: {
    label: 'VPN profile',
    create: 'New profile',
    defaults: { auto_rule: true },
    fields: [
      { key: 'accounts', label: 'Users', type: 'refs', of: 'account' },
      {
        key: 'networks',
        label: 'Networks',
        type: 'refs',
        of: 'network',
        hint: 'Any or Internet sends all the traffic of the client through the VPN',
      },
      {
        key: 'auto_rule',
        label: 'Automatic firewall rule',
        type: 'checkbox',
        hint: 'Off: the users reach only what the firewall rules allow',
      },
    ],
    columns: [
      { label: 'Users', show: (d) => names(d.accounts) },
      { label: 'Networks', show: (d) => names(d.networks) },
      { label: 'Automatic firewall rule', show: (d) => [d.auto_rule ? t('On') : t('Off')] },
    ],
  },

  vpn_site: {
    label: 'Site-to-site connection',
    create: 'New connection',
    defaults: { role: 'server', protocol: 'udp', port: 1195, auto_rule: true },
    fields: [
      {
        key: 'role',
        label: 'This end is',
        type: 'select',
        options: [
          ['server', 'Server'],
          ['client', 'Client'],
        ],
        hint: 'The server waits for the other end, and makes the file that the client imports',
      },
      {
        key: 'public_host',
        label: 'Public address',
        type: 'text',
        example: 'fw.example.com',
        hint: 'The name or address that the other end connects to',
        when: (d) => d.role === 'server',
      },
      {
        key: 'address',
        label: 'Listen on',
        type: 'ref',
        of: 'network',
        only: (o) => /:address/.test(o.id),
        hint: 'The only address of the firewall where the port opens',
        when: (d) => d.role === 'server',
      },
      {
        key: 'protocol',
        label: 'Protocol',
        type: 'select',
        options: [
          ['udp', 'UDP'],
          ['tcp', 'TCP'],
        ],
        when: (d) => d.role === 'server',
      },
      { key: 'port', label: 'Port', type: 'number', hint: 'Each connection has its own', when: (d) => d.role === 'server' },
      { key: 'local', label: 'Local networks', type: 'refs', of: 'network' },
      { key: 'remote', label: 'Remote networks', type: 'refs', of: 'network', hint: 'Those behind the other end' },
      {
        key: 'auto_rule',
        label: 'Automatic firewall rule',
        type: 'checkbox',
        hint: 'Off: only what the firewall rules allow goes through the tunnel',
      },
    ],
    columns: [
      { label: 'Tunnel', tunnel: true },
      {
        label: 'Connection',
        ends: (d) => [`OpenVPN, ${option('vpn_site', 'role', d.role)}`, d.port && `${d.protocol.toUpperCase()} ${d.port}`],
      },
    ],
  },

  wireguard_site: {
    label: 'WireGuard connection',
    about: 'Each end shows its public key here: copy it into the connection of the other end',
    create: 'New connection',
    defaults: { gateway_port: 51821, port: 51821, auto_rule: true },
    fields: [
      {
        part: 'Other end',
        key: 'gateway',
        label: 'Remote gateway',
        type: 'ref',
        of: 'network',
        hint: 'A host or a DNS host, and this end connects to it. Empty: this end only waits',
      },
      { part: 'Other end', key: 'gateway_port', label: 'Port of the gateway', type: 'number', when: (d) => d.gateway },
      {
        part: 'Other end',
        key: 'key',
        label: 'Public key of the other end',
        type: 'text',
        mono: true,
        hint: 'Only the end with this key is accepted. Empty: the connection waits',
      },
      { part: 'Other end', key: 'remote', label: 'Remote networks', type: 'refs', of: 'network', hint: 'Those behind the other end' },
      {
        part: 'This end',
        key: 'address',
        label: 'Listen on',
        type: 'ref',
        of: 'network',
        only: (o) => /:address/.test(o.id),
        hint: 'The only address of the firewall where the port opens. Empty: this end only connects',
      },
      { part: 'This end', key: 'port', label: 'Port', type: 'number', hint: 'Each connection has its own', when: (d) => d.address },
      { part: 'This end', key: 'local', label: 'Local networks', type: 'refs', of: 'network' },
      {
        part: 'This end',
        key: 'auto_rule',
        label: 'Automatic firewall rule',
        type: 'checkbox',
        hint: 'Off: only what the firewall rules allow goes through the tunnel',
      },
    ],
    columns: [
      { label: 'Tunnel', tunnel: true },
      { label: 'Connection', ends: (d) => ['WireGuard', d.address ? `UDP ${d.port}` : t('Only connects')] },
    ],
  },

  ipsec_connection: {
    label: 'IPsec connection',
    create: 'New connection',
    defaults: {
      initiate: true,
      auth: '',
      ike: 'ikev2',
      policy: 'strong',
      auto_rule: true,
      ike_encryption: 'aes256',
      ike_integrity: 'sha256',
      ike_group: 'modp2048',
      ike_lifetime: 28800,
      esp_encryption: 'aes256',
      esp_integrity: 'sha256',
      esp_group: 'modp2048',
      esp_lifetime: 3600,
    },
    fields: [
      {
        part: 'Other end',
        key: 'gateway',
        label: 'Remote gateway',
        type: 'ref',
        of: 'network',
        hint: 'A host or a DNS host. Empty: the other end has no fixed address, and this one only answers',
      },
      {
        part: 'Other end',
        key: 'initiate',
        label: 'Gateway type',
        type: 'select',
        options: [
          [true, 'Initiate connection'],
          ['', 'Respond only'],
        ],
        hint: 'Respond only: this end waits for the other one',
      },
      {
        part: 'Other end',
        key: 'auth',
        label: 'Authentication',
        type: 'select',
        options: [
          ['', 'Preshared key'],
          ['certificate', 'Certificate'],
        ],
        hint: 'The key is asked for after saving; the certificate of this end is downloaded in the list',
      },
      {
        part: 'Other end',
        key: 'certificate',
        label: 'Certificate of the other end',
        type: 'pem',
        when: (d) => d.auth === 'certificate',
        hint: 'No other one is accepted. Until it is here the connection waits',
      },
      { part: 'Other end', key: 'remote', label: 'Remote networks', type: 'refs', of: 'network', hint: 'Those behind the other end' },
      {
        part: 'This end',
        key: 'interface',
        label: 'Local interface',
        type: 'ref',
        of: 'interface',
        hint: 'The one that leads to the gateway',
      },
      { part: 'This end', key: 'local', label: 'Local networks', type: 'refs', of: 'network' },
      {
        part: 'Policy',
        key: 'ike',
        label: 'Version',
        type: 'select',
        options: [
          ['ikev2', 'IKEv2'],
          ['ikev1', 'IKEv1 (main mode)'],
        ],
        hint: 'IKEv1 only for a gateway that has nothing newer',
      },
      {
        part: 'Policy',
        key: 'policy',
        label: 'Policy',
        type: 'select',
        options: [
          ['strong', 'Strong (AES-256-GCM, SHA-384, ECP-384)'],
          ['compatible', 'Compatible (AES-256, SHA-256, MODP-2048)'],
          ['legacy', 'Legacy (AES-128, SHA-1, MODP-1024): weak'],
          ['custom', 'Own parameters'],
        ],
        hint: 'Both ends need the same',
      },
      { part: 'Policy', key: 'ike_encryption', label: 'IKE encryption', type: 'select', options: ciphers, when: custom },
      { part: 'Policy', key: 'ike_integrity', label: 'IKE integrity', type: 'select', options: integrities, when: custom },
      { part: 'Policy', key: 'ike_group', label: 'IKE group', type: 'select', options: groups, when: custom },
      { part: 'Policy', key: 'ike_lifetime', label: 'IKE lifetime (seconds)', type: 'number', when: custom },
      { part: 'Policy', key: 'esp_encryption', label: 'IPsec encryption', type: 'select', options: ciphers, when: custom },
      {
        part: 'Policy',
        key: 'esp_integrity',
        label: 'IPsec integrity',
        type: 'select',
        options: integrities,
        when: (d) => custom(d) && !/gcm|chacha/.test(d.esp_encryption),
      },
      {
        part: 'Policy',
        key: 'esp_group',
        label: 'Perfect forward secrecy',
        type: 'select',
        options: [['', 'Off'], ...groups],
        when: custom,
      },
      { part: 'Policy', key: 'esp_lifetime', label: 'IPsec lifetime (seconds)', type: 'number', when: custom },
      {
        part: 'Policy',
        key: 'auto_rule',
        label: 'Automatic firewall rule',
        type: 'checkbox',
        hint: 'Off: only what the firewall rules allow goes through the tunnel',
      },
      {
        key: 'local_id',
        label: 'Local identity',
        type: 'text',
        when: (d) => d.auth !== 'certificate',
        section: 'Advanced',
        example: 'fw.example.com',
        hint: 'Empty: the address of the interface',
      },
      {
        key: 'remote_id',
        label: 'Remote identity',
        section: 'Advanced',
        type: 'text',
        example: 'branch.example.com',
        hint: 'Empty: the address of the gateway',
      },
    ],
    columns: [
      { label: 'Tunnel', tunnel: true },
      {
        label: 'Connection',
        ends: (d) => [option('ipsec_connection', 'ike', d.ike), option('ipsec_connection', 'policy', d.policy)],
      },
    ],
  },

  dns_route: {
    label: 'Request route',
    create: 'New request route',
    nameless: true,
    about: 'Names of these domains, and of what is below them, are asked from the servers of the route.',
    fields: [
      { key: 'domain', label: 'Domain', type: 'text', example: 'corp.example.com' },
      { key: 'servers', label: 'Servers', type: 'list', example: '192.0.2.10', hint: 'Addresses of the name servers of the domain' },
      {
        key: 'unsigned',
        label: 'Not signed',
        type: 'checkbox',
        hint: 'With DNSSEC on, the answers for this domain are accepted without validation',
      },
    ],
    columns: [
      { label: 'Domain', show: (d) => [d.domain] },
      { label: 'Servers', show: (d) => d.servers || [] },
      { label: 'Validation', show: (d) => [d.unsigned && t('Not validated')] },
    ],
  },
  dhcp_server: {
    label: 'DHCP server',
    create: 'New DHCP server',
    about: 'Who gets an address is decided here and not by the firewall rules, which never see the requests.',
    defaults: { lease: 86400 },
    fields: [
      { key: 'interface', label: 'Interface', type: 'ref', of: 'interface', hint: 'One with a static IPv4 address' },
      { key: 'from', label: 'First address', type: 'text', example: '192.0.2.100' },
      { key: 'to', label: 'Last address', type: 'text', example: '192.0.2.199' },
      { key: 'gateway', label: 'Default gateway', type: 'text', hint: 'Empty: the address of the firewall' },
      { key: 'dns', label: 'Name servers', type: 'list', hint: 'Up to two. Empty: the firewall, when its resolver is on' },
      { key: 'domain', label: 'Domain', type: 'text', example: 'example.com' },
      { key: 'lease', label: 'Lease time (seconds)', type: 'number', hint: 'From 600 (10 minutes) to 2592000 (30 days)' },
      {
        key: 'known_only',
        label: 'Only known hosts',
        type: 'checkbox',
        hint: 'Only hosts with a definition that names this server get an address',
      },
    ],
    columns: [
      { label: 'Interface', show: (d) => names(d.interface) },
      { label: 'Addresses', show: (d) => [`${d.from} – ${d.to}`, d.known_only && t('Only known hosts')] },
      { label: 'Default gateway', show: (d) => [d.gateway || t('The firewall')] },
      {
        label: 'Name servers',
        show: (d) => (d.dns?.length ? d.dns : [byId('dns')?.data.networks?.length ? t('The firewall') : t('None')]),
      },
      { label: 'Domain', show: (d) => [d.domain] },
    ],
  },

  // A settings object: a page of its own (SettingsPage).
  dns: {
    label: 'DNS',
    fields: [
      {
        key: 'networks',
        label: 'Allowed networks',
        type: 'refs',
        of: 'network',
        hint: 'Empty: the resolver is off',
      },
      {
        key: 'forwarders',
        label: 'Forwarders',
        type: 'list',
        example: '192.0.2.53',
        hint: 'Empty: the firewall asks from the root servers on',
      },
      { key: 'dnssec', label: 'DNSSEC', type: 'checkbox', hint: 'Answers with a wrong signature are refused' },
    ],
  },
  ntp: {
    label: 'NTP',
    fields: [
      { key: 'networks', label: 'Allowed networks', type: 'refs', of: 'network', hint: 'Empty: nobody gets the time from the firewall' },
    ],
  },
  console: {
    label: 'Console access',
    fields: [
      { key: 'networks', label: 'Allowed networks', type: 'refs', of: 'network', hint: 'Only they reach this console' },
      { key: 'allow_any', label: 'Open to everyone', type: 'checkbox', hint: everyone, when: open },
      {
        key: 'second_factor',
        label: 'Demand a second factor',
        type: 'checkbox',
        hint: 'Who has none sets it up at the next page. Yours comes first: click your name at the top',
      },
      {
        key: 'themes',
        label: 'Themes',
        type: 'themes',
        hint: 'Each user chooses one of them at the top. Who has one that is turned off gets the default',
      },
    ],
  },
  shell: {
    label: 'Shell access',
    fields: [
      { key: 'networks', label: 'Allowed networks', type: 'refs', of: 'network', hint: 'Empty: SSH is closed to every network' },
      { key: 'port', label: 'Port', type: 'number', hint: 'While the sign-in is as the machine has it, this has to be its port too' },
      { key: 'allow_any', label: 'Open to everyone', type: 'checkbox', hint: everyone, when: open },
      {
        key: 'root',
        label: 'Sign-in of root',
        type: 'select',
        options: [
          ['', 'As this machine has it'],
          ['no', 'Never'],
          ['keys', 'Only with a public key'],
          ['yes', 'In every way'],
        ],
        hint: 'As this machine has it: the files of its SSH server count, also for the two ways below',
      },
      {
        key: 'passwords',
        label: 'Password authentication',
        type: 'checkbox',
        hint: 'Shell users sign in with their passwords',
        when: (d) => d.root,
      },
      {
        key: 'keys',
        label: 'Public key authentication',
        type: 'checkbox',
        hint: 'Shell users sign in with their keys',
        when: (d) => d.root,
      },
      { key: 'authorized', label: 'Authorized keys', type: 'keys' },
    ],
  },
  icmp: {
    label: 'ICMP',
    fields: [
      { key: 'answer_ping', label: 'Answer ping', type: 'checkbox', hint: 'The firewall answers from every network' },
      { key: 'forward_ping', label: 'Forward ping', type: 'checkbox', hint: 'From the internal networks to everywhere' },
      {
        key: 'forward_other',
        label: 'Forward other ICMP',
        type: 'checkbox',
        hint: 'Error messages of allowed connections always pass, also when this is off',
      },
    ],
  },
  advanced: {
    label: 'Advanced',
    fields: [
      {
        key: 'anti_spoofing',
        label: 'Anti-spoofing',
        type: 'checkbox',
        hint: 'Drops what enters through an interface that its source is not reached through',
      },
      { key: 'block_invalid', label: 'Block invalid packets', type: 'checkbox', hint: 'Those that belong to no connection and start none' },
      { key: 'log_broadcasts', label: 'Log dropped broadcasts', type: 'checkbox', hint: 'They are many, and rarely say anything' },
      { key: 'ftp_helper', label: 'FTP helper', type: 'checkbox', hint: 'Lets the data connections of an allowed FTP connection pass' },
      { key: 'tftp_helper', label: 'TFTP helper', type: 'checkbox', hint: 'Lets the answers of an allowed TFTP server pass' },
    ],
  },
  system: {
    label: 'System',
    fields: [
      { key: 'hostname', label: 'Host name', type: 'text', example: 'fw.example.com', hint: 'The name that the dashboard shows' },
      {
        key: 'name_servers',
        label: 'Name servers',
        type: 'list',
        hint: 'Of the firewall itself, for its DNS definitions, while its own resolver is off. Empty: those that the interfaces receive',
      },
      { key: 'ipv6', label: 'IPv6', type: 'checkbox', hint: 'Off: every IPv6 packet is dropped' },
      { key: 'organization', label: 'Organization', type: 'text' },
      { key: 'city', label: 'City', type: 'text' },
      { key: 'country', label: 'Country', type: 'text' },
      { key: 'contact', label: 'E-mail of the administrator', type: 'text', example: 'admin@example.com' },
      {
        key: 'time_zone',
        label: 'Time zone',
        type: 'text',
        example: 'Europe/Berlin',
        suggest: () => Intl.supportedValuesOf('timeZone'),
        hint: 'Empty: the one that the machine has',
      },
      {
        key: 'time_servers',
        label: 'Time servers',
        type: 'list',
        example: 'pool.ntp.org',
        hint: 'Names or addresses. Empty: those of the Debian project',
      },
    ],
  },
  vpn: {
    label: 'VPN server',
    fields: [
      { key: 'enabled', label: 'Server on', type: 'checkbox' },
      {
        key: 'public_host',
        label: 'Public address',
        type: 'text',
        example: 'vpn.example.com',
        hint: 'The name or address that the clients connect to',
      },
      {
        key: 'address',
        label: 'Listen on',
        type: 'ref',
        of: 'network',
        only: (o) => /:address/.test(o.id),
        hint: 'The only address of the firewall where the port opens',
      },
      {
        key: 'protocol',
        label: 'Protocol',
        type: 'select',
        options: [
          ['udp', 'UDP'],
          ['tcp', 'TCP'],
        ],
        hint: 'UDP is faster; TCP passes where only the web is open',
      },
      { key: 'port', label: 'Port', type: 'number' },
      { key: 'pool_ipv4', label: 'IPv4 addresses of the clients', type: 'text', example: '10.242.2.0/24' },
      { key: 'pool_ipv6', label: 'IPv6 addresses of the clients', type: 'text', example: 'fd00:1234::/64' },
      { key: 'dns', label: 'Name servers of the clients', type: 'list' },
      { key: 'domain', label: 'Domain of the clients', type: 'text', example: 'example.com' },
    ],
  },
  wireguard: {
    label: 'WireGuard',
    fields: [
      { key: 'enabled', label: 'Server on', type: 'checkbox' },
      {
        key: 'public_host',
        label: 'Public address',
        type: 'text',
        example: 'vpn.example.com',
        hint: 'The name or address that the clients connect to',
      },
      {
        key: 'address',
        label: 'Listen on',
        type: 'ref',
        of: 'network',
        only: (o) => /:address/.test(o.id),
        hint: 'The only address of the firewall where the port opens',
      },
      {
        key: 'port',
        label: 'Port',
        type: 'number',
        hint: 'UDP. The files of the devices name it: after a change each one needs a new file',
      },
      { key: 'pool_ipv4', label: 'IPv4 addresses of the clients', type: 'text', example: '10.242.3.0/24' },
      { key: 'pool_ipv6', label: 'IPv6 addresses of the clients', type: 'text', example: 'fd00:1234:0:1::/64' },
      { key: 'dns', label: 'Name servers of the clients', type: 'list' },
    ],
  },
  ips: {
    label: 'Intrusion prevention',
    fields: [
      { key: 'enabled', label: 'Inspect the traffic', type: 'checkbox' },
      {
        key: 'networks',
        label: 'Protected networks',
        type: 'refs',
        of: 'network',
        hint: 'Those inside. What the firewall forwards to them and from them is inspected',
      },
      {
        key: 'failure',
        label: 'While it does not work',
        type: 'select',
        options: [
          ['pass', 'Let pass'],
          ['stop', 'Block'],
        ],
        hint: 'Block: the traffic of the protected networks stops until it works again',
      },
      {
        key: 'source',
        label: 'Rules from',
        type: 'select',
        options: [
          ['', 'Community'],
          ['account', 'My account'],
        ],
        hint: 'My account: those of your account at snort.org, free or paid, in the place of the community rules',
      },
      {
        key: 'licence',
        label: 'Licence',
        type: 'checkbox',
        when: (d) => d.source === 'account',
        hint: 'I accepted the licence of the rules at snort.org, and may use them here',
      },
      { key: 'keep_days', label: 'Keep the events for (days)', type: 'number', hint: 'From 1 to 365' },
    ],
  },
  usage: {
    label: 'Network usage',
    fields: [
      { key: 'enabled', label: 'Measure', type: 'checkbox', hint: 'Who uses the network, with which application and where to' },
      {
        key: 'interfaces',
        label: 'Interfaces',
        type: 'refs',
        of: 'interface',
        hint: 'Those inside: on the way to the Internet every host has the address of the firewall',
      },
      { key: 'keep_days', label: 'Keep the history for (days)', type: 'number', hint: 'From 1 to 365' },
    ],
  },
  uplinks: {
    label: 'Uplinks',
    fields: [
      {
        key: 'interfaces',
        label: 'Interfaces',
        type: 'refs',
        of: 'interface',
        ordered: true,
        hint: 'Those that lead to the Internet, the one to prefer first. Here they are before the second one gets its default gateway',
      },
      {
        key: 'enabled',
        label: 'Watch and switch',
        type: 'checkbox',
        hint: 'Off: only the order counts, and nobody asks whether they work',
      },
      {
        key: 'addresses',
        label: 'Monitored addresses',
        type: 'list',
        example: '192.0.2.53, 2001:db8::53',
        hint: 'Up to three of each family, far behind the provider. Without one its gateway is asked, which often answers although the provider has no Internet',
        when: (d) => d.enabled,
      },
      { key: 'failed', label: 'Failed after', type: 'number', hint: 'Seconds without any answer, 2 to 60', when: (d) => d.enabled },
      {
        key: 'return',
        label: 'Used again after',
        type: 'number',
        hint: 'Seconds of answers without a break, 10 to 3600',
        when: (d) => d.enabled,
      },
      {
        key: 'stay',
        label: 'Do not go back',
        type: 'checkbox',
        hint: 'The one that took over stays in use for as long as it works',
        when: (d) => d.enabled,
      },
    ],
  },
  remotelog: {
    label: 'Remote log',
    fields: [
      { key: 'enabled', label: 'Send the firewall log', type: 'checkbox', hint: 'Only what is logged from then on' },
      { key: 'server', label: 'Log server', type: 'text', example: 'log.example.com' },
      {
        key: 'protocol',
        label: 'Protocol',
        type: 'select',
        options: [
          ['tls', 'TLS'],
          ['tcp', 'TCP'],
          ['udp', 'UDP'],
        ],
        hint: 'With TCP and UDP the messages go in clear: anybody on the way can read and change them',
      },
      { key: 'port', label: 'Port', type: 'number', hint: 'Usually 6514 with TLS, and 514 with TCP or UDP' },
      {
        key: 'ca',
        label: 'Authority',
        type: 'pem',
        when: (d) => d.protocol === 'tls',
        hint: 'The certificate of the authority that signed the one of the log server. Empty: the public authorities count',
      },
    ],
  },
  notifications: {
    label: 'Notifications',
    fields: [
      {
        key: 'enabled',
        label: 'Send messages',
        type: 'checkbox',
        hint: 'What the dashboard warns about, when it begins and when it is over',
      },
      { key: 'server', label: 'Mail server', type: 'text', example: 'smtp.example.com', hint: 'The server that takes the messages' },
      { key: 'port', label: 'Port', type: 'number', hint: 'Usually 587 with STARTTLS, and 465 with TLS' },
      {
        key: 'security',
        label: 'Protection',
        type: 'select',
        options: [
          ['starttls', 'STARTTLS'],
          ['tls', 'TLS from the start'],
          ['none', 'None'],
        ],
        hint: 'The certificate of the server has to be valid. None is only for a server that asks for no password',
      },
      {
        key: 'username',
        label: 'User',
        type: 'text',
        example: 'firewall@example.com',
        hint: 'Empty: the server asks for none',
        when: (d) => d.security !== 'none',
      },
      { key: 'from', label: 'Sender', type: 'text', example: 'firewall@example.com' },
      { key: 'to', label: 'Recipients', type: 'list', example: 'admin@example.com' },
      {
        key: 'language',
        label: 'Language of the messages',
        type: 'select',
        options: languages,
      },
      { key: 'services', label: 'Services and tunnels', type: 'checkbox', hint: 'One that is on and does not run, or is down' },
      { key: 'links', label: 'Interfaces and cables', type: 'checkbox', hint: 'A card without a cable, or an address that overlaps' },
      { key: 'disk', label: 'Space on the disk', type: 'checkbox', hint: 'Less than 10% is free' },
      { key: 'certificates', label: 'Certificates that end', type: 'checkbox', hint: 'Within 14 days' },
      { key: 'restart', label: 'Restart of the machine', type: 'checkbox', hint: 'After each start' },
      { key: 'undone', label: 'Changes that were undone', type: 'checkbox', hint: 'Nobody confirmed them in time' },
      { key: 'sign_ins', label: 'Refused sign-ins', type: 'checkbox', hint: 'So many that the firewall refuses more for a while' },
    ],
  },
}

export const classes = {
  network: ['host', 'network', 'range', 'dns_host', 'dns_group', 'address_list', 'network_group'],
  service: ['service', 'service_group'],
  interface: ['interface'],
  time: ['time_period'],
  dhcp: ['dhcp_server'],
  account: [], // they have a page of their own
}

// The boxes of a page of settings: each has an explanation and is applied alone. A kind that is not here has one box
// with all its fields.
export const settings = {
  console: [{ kind: 'console', fields: ['networks', 'allow_any', 'second_factor'] }],
  themes: [{ kind: 'console', label: 'Themes', fields: ['themes'] }],
  organization: [
    {
      kind: 'system',
      label: 'Organizational information',
      about: 'Whose firewall this is. It is only information, for who looks after it.',
      fields: ['organization', 'city', 'country', 'contact'],
    },
  ],
  hostname: [
    {
      kind: 'system',
      label: 'Host name',
      about: 'The whole name of this firewall, as other machines know it. The machine takes this name too.',
      fields: ['hostname'],
    },
    {
      kind: 'system',
      label: 'Name resolution',
      about: 'The DNS servers that the firewall itself asks. The machines of the networks have their own page: Network Services, DNS.',
      fields: ['name_servers'],
    },
    {
      kind: 'system',
      label: 'IPv6',
      about: 'IPv6 has rules, routes and VPN addresses like IPv4. Turn it off only when no network uses it.',
      fields: ['ipv6'],
    },
  ],
  dns: [
    {
      kind: 'dns',
      label: 'Resolver',
      about:
        'The networks whose hosts may ask the firewall for names. The firewall opens the port for them by itself, and asks its own resolver from then on.',
      fields: ['networks'],
    },
    {
      kind: 'dns',
      label: 'Forwarders',
      about: 'Name servers that the questions are sent to, such as those of the provider.',
      fields: ['forwarders'],
    },
    {
      kind: 'dns',
      label: 'DNSSEC',
      about:
        'Validates the signatures of the domains that have them. Forwarders and servers of request routes have to pass the signatures on, or their names stop being answered.',
      fields: ['dnssec'],
    },
  ],
  ntp: [
    {
      kind: 'ntp',
      label: 'NTP server',
      about:
        'The networks whose hosts may ask the firewall for the time. It answers once its own clock is right: see System settings, Time and date.',
      fields: ['networks'],
    },
  ],
  time: [
    {
      kind: 'system',
      label: 'Time zone',
      about: 'The logs, the time periods of rules and the daily backup follow it. The console shows the hours in the zone of your browser.',
      fields: ['time_zone'],
    },
    {
      kind: 'system',
      label: 'Time servers (NTP)',
      about: 'A right clock is needed by certificates, VPN and logs. The firewall asks these servers for it.',
      fields: ['time_servers'],
    },
  ],
  shell: [
    {
      kind: 'shell',
      label: 'Shell access',
      about: 'Who reaches the SSH server of this machine. Name only the networks of administrators, or none.',
      fields: ['networks', 'port', 'allow_any'],
    },
    {
      kind: 'shell',
      label: 'Authentication',
      about:
        'Sign in as loginuser, and become root there with su. Keys are safer than passwords. The change is undone unless you confirm it: try a new sign-in by SSH before that.',
      fields: ['root', 'passwords', 'keys'],
    },
    {
      kind: 'shell',
      label: 'Authorized keys',
      about: 'The public key of each person, one a line. They count besides the keys that a user has in the own home.',
      fields: ['authorized'],
    },
  ],
  uplinks: [
    {
      kind: 'uplinks',
      label: 'Uplinks',
      about:
        'The first uplink that works carries the traffic, for IPv4 and IPv6 apart. When it fails the next one takes over: what was translated to the address of the first one ends, and the clients open it again. Networks that are masqueraded on one of them are masqueraded on each.',
    },
  ],
  remotelog: [
    {
      kind: 'remotelog',
      label: 'Remote log',
      about:
        'Each entry of the firewall log also goes to this server, as a syslog message. While the server does not answer they wait in the log. With it on, who talks to whom leaves the firewall.',
    },
  ],
  notifications: [
    {
      kind: 'notifications',
      label: 'Messages by mail',
      fields: ['enabled', 'server', 'port', 'security', 'username', 'from', 'to', 'language'],
    },
  ],
  told: [
    {
      kind: 'notifications',
      label: 'What is told',
      about:
        'A problem is told after it lasted for a minute. One that comes and goes is told at most four times in an hour, with how often it happened.',
      fields: ['services', 'links', 'disk', 'certificates', 'restart', 'undone', 'sign_ins'],
    },
  ],
  ips: [
    { kind: 'ips', label: 'Protection', fields: ['enabled', 'networks', 'failure', 'keep_days'] },
    { kind: 'ips', label: 'Source of the rules', fields: ['source', 'licence'] },
  ],
  usage: [
    {
      kind: 'usage',
      about:
        'Totals by hour of each host inside and its applications are kept; single connections never are. On these cards packets are no longer joined into larger ones, which lowers the highest speed of the firewall.',
    },
  ],
}

// labelOf names an object in a title or a message; what has no name of its own is known by its position.
export function labelOf(o) {
  if (o.name) return o.name
  const n = config.objects.filter((x) => x.kind === o.kind).findIndex((x) => x.id === o.id) + 1
  return `${t(kinds[o.kind]?.label || o.kind)}${n ? ' ' + n : ''}`
}

// toForm gives the values of the fields of a form, and clean the data of a form as the server accepts it: nothing
// empty, and nothing of a field that the form does not show. A key with a dot is inside an object.
export function toForm(kind, data) {
  if (!data) return { ...kinds[kind].defaults }
  const value = (f) => f.key.split('.').reduce((v, k) => v?.[k], data) ?? (f.type === 'select' ? '' : undefined) // absent: off
  return Object.fromEntries(kinds[kind].fields.map((f) => [f.key, value(f)]))
}
export function clean(kind, data) {
  const out = {}
  for (const f of kinds[kind].fields) {
    const v = typeof data[f.key] === 'string' ? data[f.key].trim() : data[f.key]
    if ((f.when && !f.when(data)) || v === '' || v == null) continue
    const [key, inner] = f.key.split('.')
    if (inner) out[key] = { ...out[key], [inner]: v }
    else out[key] = v
  }
  return out
}
