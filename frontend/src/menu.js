// The menu, in the order and with the names of UTM for what exists here. An entry is its label, its address and, when
// it has more than one page, their tabs.
import {
  LayoutDashboard,
  LifeBuoy,
  Network,
  ScrollText,
  ServerCog,
  Settings,
  ShieldCheck,
  Tags,
  UserRoundKey,
  Waypoints,
} from 'lucide-vue-next'

export const menu = [
  { label: 'Dashboard', icon: LayoutDashboard, to: '/' },
  {
    label: 'Management',
    icon: Settings,
    items: [
      [
        'System settings',
        '/management/system',
        [
          ['Organizational', '/management/system'],
          ['Host name', '/management/hostname'],
          ['Time and date', '/management/time'],
          ['Shell access', '/management/shell'],
        ],
      ],
      [
        'Console settings',
        '/management/console',
        [
          ['Console access', '/management/console'],
          ['HTTPS certificate', '/management/certificate'],
          ['API', '/management/api'],
          ['Themes', '/management/themes'],
        ],
      ],
      ['System updates', '/management/updates'],
      [
        'Notifications',
        '/management/notifications',
        [
          ['Mail server', '/management/notifications'],
          ['What is told', '/management/notifications/told'],
        ],
      ],
      ['Backup/Restore', '/management/backups'],
      ['Import from UTM', '/management/import'],
      ['Changelog', '/management/changelog'],
      ['Access log', '/management/access-log'],
    ],
  },
  {
    label: 'Definitions & Users',
    icon: Tags,
    items: [
      ['Overview', '/definitions'],
      ['Network definitions', '/definitions/networks'],
      ['Service definitions', '/definitions/services'],
      ['Time period definitions', '/definitions/time-periods'],
      ['Users', '/definitions/users'],
    ],
  },
  {
    label: 'Interfaces & Routing',
    icon: Network,
    items: [
      [
        'Interfaces',
        '/interfaces/interfaces',
        [
          ['Interfaces', '/interfaces/interfaces'],
          ['Hardware', '/interfaces/hardware'],
        ],
      ],
      ['Static routing', '/interfaces/routes'],
      ['Uplinks', '/interfaces/uplinks'],
    ],
  },
  {
    label: 'Network Services',
    icon: ServerCog,
    items: [
      [
        'DNS',
        '/services/dns',
        [
          ['Resolver', '/services/dns'],
          ['Request routing', '/services/dns-routes'],
        ],
      ],
      [
        'DHCP',
        '/services/dhcp',
        [
          ['Servers', '/services/dhcp'],
          ['Leases', '/services/leases'],
        ],
      ],
      ['NTP', '/services/ntp'],
    ],
  },
  {
    label: 'Network Protection',
    icon: ShieldCheck,
    items: [
      [
        'Firewall',
        '/protection/firewall/rules',
        [
          ['Rules', '/protection/firewall/rules'],
          ['ICMP', '/protection/firewall/icmp'],
          ['Advanced', '/protection/firewall/advanced'],
        ],
      ],
      [
        'NAT',
        '/protection/nat/masquerading',
        [
          ['Masquerading', '/protection/nat/masquerading'],
          ['NAT', '/protection/nat/rules'],
        ],
      ],
      [
        'Intrusion prevention',
        '/protection/ips',
        [
          ['Global', '/protection/ips'],
          ['Attack patterns', '/protection/ips/patterns'],
          ['Changed rules', '/protection/ips/changed'],
          ['Exceptions', '/protection/ips/exceptions'],
          ['Events', '/protection/ips/events'],
        ],
      ],
    ],
  },
  {
    label: 'Site-to-site VPN',
    icon: Waypoints,
    items: [
      ['IPsec', '/site-to-site/ipsec'],
      ['OpenVPN', '/site-to-site/openvpn'],
      ['WireGuard', '/site-to-site/wireguard'],
    ],
  },
  {
    label: 'Remote Access',
    icon: UserRoundKey,
    items: [
      [
        'OpenVPN',
        '/remote-access/profiles',
        [
          ['Profiles', '/remote-access/profiles'],
          ['Connections', '/remote-access/connections'],
          ['Settings', '/remote-access/settings'],
        ],
      ],
      [
        'WireGuard',
        '/remote-access/wireguard',
        [
          ['Devices', '/remote-access/wireguard'],
          ['Settings', '/remote-access/wireguard-settings'],
        ],
      ],
    ],
  },
  {
    label: 'Logging & Reporting',
    icon: ScrollText,
    items: [
      [
        'Firewall log',
        '/logs/firewall/live',
        [
          ['Live log', '/logs/firewall/live'],
          ['Search', '/logs/firewall/search'],
        ],
      ],
      ['Remote log', '/logs/remote'],
      [
        'Network usage',
        '/reporting/usage',
        [
          ['Now', '/reporting/usage'],
          ['Flows', '/reporting/usage-flows'],
          ['One host', '/reporting/usage-host'],
          ['History', '/reporting/usage-history'],
          ['Settings', '/reporting/usage-settings'],
        ],
      ],
    ],
  },
  { label: 'Support', icon: LifeBuoy, items: [['Packet capture', '/support/capture']] },
]

// placeOf finds the group, the entry and the tab of an address
export function placeOf(path) {
  for (const group of menu) {
    if (group.to === path) return { group }
    for (const entry of group.items || []) {
      const tab = entry[2]?.find((x) => x[1] === path)
      if (tab || entry[1] === path) return { group, entry, tab }
    }
  }
}

const pages = {
  account: '/definitions/users',
  interface: '/interfaces/interfaces',
  route: '/interfaces/routes',
  uplinks: '/interfaces/uplinks',
  rule: '/protection/firewall/rules',
  masquerading: '/protection/nat/masquerading',
  nat: '/protection/nat/rules',
  ips: '/protection/ips',
  ips_exception: '/protection/ips/exceptions',
  ipsec_connection: '/site-to-site/ipsec',
  vpn_site: '/site-to-site/openvpn',
  wireguard_site: '/site-to-site/wireguard',
  vpn_profile: '/remote-access/profiles',
  time_period: '/definitions/time-periods',
  service: '/definitions/services',
  service_group: '/definitions/services',
  console: '/management/console',
  shell: '/management/shell',
  system: '/management/hostname',
  notifications: '/management/notifications',
  remotelog: '/logs/remote',
  icmp: '/protection/firewall/icmp',
  advanced: '/protection/firewall/advanced',
  vpn: '/remote-access/settings',
  wireguard: '/remote-access/wireguard-settings',
  usage: '/reporting/usage-settings',
  dns: '/services/dns',
  dns_route: '/services/dns-routes',
  dhcp_server: '/services/dhcp',
  ntp: '/services/ntp',
}

// iconFor is the picture of the group of the menu that a kind is in
export const iconFor = (kind) => placeOf(pages[kind])?.group.icon

// linkTo gives the page of an object, where it is found by its name, and the way there in the menu
export function linkTo(o) {
  const path =
    pages[o.kind] || (o.id.startsWith('account:') || !o.id.startsWith('svc:') ? '/definitions/networks' : '/definitions/services')
  const p = placeOf(path)
  const place = [p.group.label, p.entry[0], p.tab?.[0]].filter((x, i, all) => x && x !== all[i - 1])
  const settings = path.startsWith('/management') || ['icmp', 'advanced', 'vpn', 'wireguard', 'usage', 'ips', 'dns', 'ntp'].includes(o.kind)
  return { to: { path, query: settings ? {} : { find: o.name || o.id } }, place }
}
