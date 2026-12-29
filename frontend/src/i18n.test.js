import { readdirSync, readFileSync } from 'node:fs'
import { expect, test } from 'vite-plus/test'
import { actions, groups, outcomes } from './ips'
import { kinds, settings } from './kinds'
import es, { server as esServer } from './es'
import ptBR, { server } from './pt-BR'

const read = (f) => readFileSync(new URL(f, import.meta.url), 'utf8')

test('every text of the console is translated', () => {
  const texts = Object.values(kinds).flatMap((k) => [
    k.label,
    k.create,
    k.about,
    ...(k.columns || []).map((c) => c.label),
    ...k.fields.flatMap((f) => [f.label, f.hint, f.section, f.part, ...(f.options || []).map((o) => o[1])]),
  ])
  texts.push(...Object.values(groups).flat(), ...Object.values(actions), ...Object.values(outcomes))
  texts.push(...Object.values(settings).flatMap((boxes) => boxes.flatMap((b) => [b.label, b.about])))
  for (const f of readdirSync(new URL('.', import.meta.url), { recursive: true }).filter((f) =>
    /\.vue$|^(kinds|menu|objects|ips)\.js$/.test(f),
  )) {
    const source = read(f)
    texts.push(...[...source.matchAll(/\bt\('([^']+)'/g)].map((m) => m[1]))
    // tables of labels in the scripts: 'Label' after "label:", in menu pairs and in the maps of states
    texts.push(
      ...[...source.matchAll(/label: '([^']+)'|\['([^']+)', '\/|(?:add|change|delete|reorder|active|pending|undone): '([^']+)'/g)].map(
        (m) => m[1] || m[2] || m[3],
      ),
    )
  }
  expect([...new Set(texts)].filter((x) => x && !(x in ptBR))).toEqual([])
})

test('every message of the server is translated', () => {
  const shape = (s) => s.replace(/\{\w+\}/g, '{}')
  const known = new Set(Object.keys(server).map(shape))
  const messages = []
  for (const f of [
    'model/validate.go',
    'model/document.go',
    'model/list.go',
    'model/ips.go',
    'ips/ips.go',
    'ips/engine.go',
    'agent/ips.go',
    'agent/ips_linux.go',
    'service/ips.go',
    'server/ips.go',
    'agent/lists.go',
    'service/lists.go',
    'fetch/fetch.go',
    'model/period.go',
    'model/services.go',
    'agent/services.go',
    'agent/capture.go',
    'agent/updates.go',
    'service/updates.go',
    'server/capture.go',
    'pcap/pcap.go',
    'service/service.go',
    'service/answers.go',
    'service/setup.go',
    'service/tokens.go',
    'store/store.go',
    'store/accounts.go',
    'server/api.go',
    'service/apply.go',
    'agent/agent.go',
    'agent/socket.go',
    'agent/vpn.go',
    'agent/vpn_openvpn.go',
    'agent/machine.go',
    'service/vpn.go',
    'service/vpn_openvpn.go',
    'service/vpn_site.go',
    'service/vpn_ipsec.go',
    'agent/vpn_wireguard.go',
    'agent/vpn_wireguard_site.go',
    'service/vpn_wireguard.go',
    'store/devices.go',
    'service/monitor.go',
    'service/alerts.go',
    'service/uplinks.go',
    'service/mail.go',
    'service/remotelog.go',
    'model/kinds.go',
    'service/backup.go',
    'backup/backup.go',
    'server/log.go',
    'server/usage.go',
    'service/usage.go',
    'ntopng/client.go',
    'agent/usage.go',
    'server/import.go',
    'utmimport/backup.go',
    'utmimport/translate.go',
    'utmimport/rules.go',
    'storable/storable.go',
  ]) {
    for (const line of read(`../../internal/${f}`).split('\n')) {
      if (
        !/v\.(fail|check|address|clients)\(|errors\.New|x\.reject\(|s\.Problem = "|x\.problem = |f\.Problem|refusal\{\d|check\(|Issue\{|p\.Detail = |warn\(|needs it"|append\(\*?notes|bad\("|append\(remarks|t\.add\(ref|\[\]string\{"[a-z]|say\("|(undone|guess|restart)Text\s+= "|text: "|text :?= "|^\t"\w+":\s+"/.test(
          line,
        )
      )
        continue
      const joined = line
        .replace(/\.Event = .*/, '')
        .replace(/"\s*\+\s*\w+\s*\+\s*"/g, '%s')
        .replace(/"\s*\+\s*[\w.[\]]+/g, '%s"')
      messages.push(...[...joined.matchAll(/"((?:[^"\\]|\\.)*)"/g)].map((m) => m[1]).filter((m) => m.includes(' ') && /[a-z]/.test(m)))
    }
  }
  expect(messages.length).toBeGreaterThan(80)
  expect([...new Set(messages.map((m) => shape(m.replace(/%[sqdv]/g, '{}').replace('%%', '%'))))].filter((m) => !known.has(m))).toEqual([])
})

test('Spanish has the same texts, with the same places for values', () => {
  const places = (s) => (s.match(/\{\w+\}/g) || []).sort().join()
  for (const [pt, one] of [
    [ptBR, es],
    [server, esServer],
  ]) {
    expect(Object.keys(pt).filter((k) => !one[k])).toEqual([])
    expect(Object.keys(one).filter((k) => !pt[k] || places(k) !== places(one[k]))).toEqual([])
  }
})
