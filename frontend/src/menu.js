// The menu, in the order and with the names of UTM for what exists here. An entry is its label, its address and, when
// it has more than one page, their tabs.
import { LayoutDashboard, Network, ScrollText, Settings, ShieldCheck, Tags, UserRoundKey, Waypoints } from 'lucide-vue-next'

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
          ['System', '/management/system'],
          ['Shell access', '/management/shell'],
        ],
      ],
      [
        'Console settings',
        '/management/console',
        [
          ['Console access', '/management/console'],
          ['HTTPS certificate', '/management/certificate'],
        ],
      ],
      ['Backup/Restore', '/management/backups'],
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
    ],
  },
  {
    label: 'Site-to-site VPN',
    icon: Waypoints,
    items: [
      ['IPsec', '/site-to-site/ipsec'],
      ['OpenVPN', '/site-to-site/openvpn'],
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
    ],
  },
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
