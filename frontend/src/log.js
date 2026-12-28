// What an entry of the firewall log is called, and the words that filter it.
import { byId } from './api'
import { t } from './i18n'
import { labelOf } from './kinds'

export const special = { default: 'Default drop', spoofed: 'Forged address', invalid: 'Invalid packet' }

// ruleName is the name or position of now; of a deleted rule only the identifier is left.
export function ruleName(id) {
  if (special[id]) return t(special[id])
  const o = byId(id)
  return o ? labelOf(o) : id || ''
}

export function place(id) {
  const page = { rule: '/protection/firewall/rules', nat: '/protection/nat/rules' }[byId(id)?.kind]
  return page && { path: page, query: { find: id } }
}

// captureOf opens the capture of the packets of an entry.
export const captureOf = (e) => ({
  path: '/support/capture',
  query: {
    device: e.in || e.out,
    a: e.source,
    b: e.target,
    protocol: { tcp: 'tcp', udp: 'udp', icmp: 'icmp', icmpv6: 'icmp', 'ipv6-icmp': 'icmp', esp: 'esp' }[e.protocol?.toLowerCase()],
    port: e.target_port || undefined,
  },
})

// matches tells whether an entry has every word, and none of those with a leading dash.
export function matches(entry, words) {
  if (entry.suppressed) return true
  const text =
    `${entry.action} ${entry.rule} ${ruleName(entry.rule)} ${entry.in} ${entry.out} ${entry.protocol} ${entry.source}:${entry.source_port} ${entry.target}:${entry.target_port}`.toLowerCase()
  return words
    .toLowerCase()
    .split(/\s+/)
    .every((w) => !w || w === '-' || (w[0] === '-' ? !text.includes(w.slice(1)) : text.includes(w)))
}
