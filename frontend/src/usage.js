// Who uses the network: its state, asked while a page of it is open, and the interface that the pages show.
import { computed, onMounted, onUnmounted, reactive } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, byId, config } from './api'

export const usage = reactive({ known: false, state: 'off', problem: '', version: '', most: 0, disk_full: false, zone: '', interfaces: [] })

export async function loadUsage() {
  try {
    Object.assign(usage, { problem: '', version: '' }, await api('GET', '/usage', undefined, true), { known: true })
  } catch {
    usage.known = false
  }
}

// every calls something now and then again while the page is open
export function every(ms, run) {
  let timer
  onMounted(() => (run(), (timer = setInterval(run, ms))))
  onUnmounted(() => clearInterval(timer))
}

export function useUsage() {
  const route = useRoute()
  const router = useRouter()
  every(5000, loadUsage)
  const chosen = computed(() => usage.interfaces.find((i) => i.id === route.query.interface)?.id || usage.interfaces[0]?.id || '')
  const set = (more) => {
    const query = Object.fromEntries(Object.entries({ ...route.query, ...more }).filter(([, v]) => v))
    return router.replace({ query })
  }
  return { chosen, set, route }
}

export const toHost = (inter, address) => ({ path: '/reporting/usage-host', query: { interface: inter, address } })
export const toLog = (address, port) => ({ path: '/logs/firewall/search', query: { address, ...(port && { port }) } })

const same = (a, b) => a && b && a.toLowerCase() === b.toLowerCase()
export const hostOf = (address) =>
  config.objects.find((o) => o.kind === 'host' && (same(o.data.ipv4, address) || same(o.data.ipv6, address)))
export function serviceOf({ protocol, server }) {
  const fits = (o) =>
    o.kind === 'service' &&
    String(o.data.destination || '') === String(server.port) &&
    !o.data.source &&
    [protocol, 'tcp_udp'].includes(o.data.protocol)
  const all = [...config.predefined, ...config.objects].filter(fits)
  return all.find((o) => o.data.protocol === protocol) || all[0]
}

// stepsOf are the forms for a rule from a flow: first the definitions that it has none of
export function stepsOf(flow) {
  const steps = []
  for (const [key, end] of [
    ['source', flow.client],
    ['destination', flow.server],
  ]) {
    if (hostOf(end.address)) continue
    steps.push({
      key,
      object: { kind: 'host', name: end.name || end.address, data: { [end.address.includes(':') ? 'ipv6' : 'ipv4']: end.address } },
    })
  }
  const ports = ['tcp', 'udp'].includes(flow.protocol)
  if (ports && !serviceOf(flow))
    steps.push({
      key: 'service',
      object: {
        kind: 'service',
        name: `${flow.application || flow.protocol.toUpperCase()} ${flow.server.port}`,
        data: { protocol: flow.protocol, destination: String(flow.server.port) },
      },
    })
  return steps
}

export function ruleOf(flow, made = {}) {
  const service = made.service || (['tcp', 'udp'].includes(flow.protocol) && serviceOf(flow)?.id)
  return {
    kind: 'rule',
    data: {
      sources: [made.source || hostOf(flow.client.address)?.id].filter((id) => byId(id)),
      services: [service].filter((id) => id && byId(id)),
      destinations: [made.destination || hostOf(flow.server.address)?.id].filter((id) => byId(id)),
      action: 'drop',
      log: true,
    },
  }
}

// days gives the first and the last day of a period, by the clocks of the firewall
export function daysOf(period, zone, now = Date.now()) {
  const today = new Intl.DateTimeFormat('en-CA', { timeZone: zone || 'UTC' }).format(now)
  const back = (n) => new Date(Date.parse(today) - n * 86400e3).toISOString().slice(0, 10)
  return { today: [today, today], yesterday: [back(1), back(1)], week: [back(6), today], month: [back(30), today] }[period]
}
