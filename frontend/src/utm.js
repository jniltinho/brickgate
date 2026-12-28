// The import of a UTM 9 backup: how each kind and state is called, and its report as a file.
import { Ban, Check, CircleCheck, Minus, TriangleAlert } from 'lucide-vue-next'

export const states = {
  imported: { label: 'Imported', icon: Check, tone: 'text-ok' },
  existing: { label: 'Already here', icon: CircleCheck, tone: 'text-fg-muted' },
  incomplete: { label: 'Incomplete', icon: TriangleAlert, tone: 'text-warn' },
  unsupported: { label: 'Not supported', icon: Ban, tone: 'text-err' },
  not_needed: { label: 'Not needed', icon: Minus, tone: 'text-fg-muted' },
}

const groups = { network: 'Networks', service: 'Services', time: 'Time periods', interface: 'Interfaces', route: 'Routes' }
export const groupOf = (kind) =>
  kind === 'packetfilter/packetfilter'
    ? 'Firewall rules'
    : kind.startsWith('packetfilter/')
      ? 'NAT and masquerading'
      : groups[kind.split('/')[0]]
export const allGroups = ['Firewall rules', 'NAT and masquerading', ...Object.values(groups)]

// a spreadsheet would run a cell that starts like a formula
const cell = (v) => {
  const s = String(v ?? '')
  return `"${(/^[=+\-@\t\r]/.test(s) ? "'" + s : s).replaceAll('"', '""')}"`
}
export const csv = (rows) => '\ufeff' + rows.map((r) => r.map(cell).join(';')).join('\r\n') + '\r\n'
