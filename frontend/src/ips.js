// Intrusion prevention: its state, asked while a page of it is open, and what its pages share.
import { reactive } from 'vue'
import { api, byId, loadConfig } from './api'
import { ruleOf } from './usage'

export const ips = reactive({ known: false, state: 'off' })
const take = (st) => {
  for (const k of Object.keys(ips)) delete ips[k]
  Object.assign(ips, st, { known: true })
}
export async function loadIPS() {
  try {
    take(await api('GET', '/ips', undefined, true))
  } catch {
    ips.known = false
  }
}
export const askIPS = async (path) => take(await api('POST', '/ips/' + path))

export const groups = {
  os: ['Operating systems', 'Attacks on the systems of the protected networks, such as Windows and Linux'],
  servers: ['Servers', 'Attacks on web, mail and database servers and other services'],
  clients: ['Client software', 'Attacks on browsers, office programs and plug-ins, in what they download'],
  protocols: ['Protocol anomalies', 'Traffic that misuses a protocol, such as DNS, FTP or VoIP'],
  malware: ['Malware', 'Programs that were taken over and talk to who controls them'],
}
export const actions = { off: 'Off', warn: 'Only warn', block: 'Block' }
export const outcomes = { blocked: 'Blocked', warned: 'Only warned', missed: 'Not blocked' }

// saveIPS changes a part of the settings: change gets a copy of them
export async function saveIPS(change) {
  const { id, kind, name, comment, version, data } = byId('ips')
  const now = JSON.parse(JSON.stringify(data))
  change(now)
  await api('PUT', `/objects/${id}`, { kind, name, comment, version, data: now })
  await loadConfig()
}
export const changeOf = (sid) => byId('ips').data.changed?.find((c) => c.sid === sid)
export function setChange(sid, action) {
  return saveIPS((d) => {
    d.changed = (d.changed || []).filter((c) => c.sid !== sid)
    if (action) d.changed = [...d.changed, { sid, action }].sort((a, b) => a.sid - b.sid)
  })
}

// flowOf tells who opened the connection of an event, as well as its ports let one know: a server has the lower one
export function flowOf(e) {
  const [a, b] = [
    { address: e.source, port: e.source_port },
    { address: e.destination, port: e.destination_port },
  ]
  const [client, server] = a.port && a.port < b.port ? [b, a] : [a, b]
  return { protocol: e.protocol, client, server }
}
export function exceptionOf(flow, made) {
  const { sources, services, destinations } = ruleOf(flow, made).data
  return { kind: 'ips_exception', data: { sources, services: services.length ? services : ['svc:any'], destinations } }
}
