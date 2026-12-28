<script setup>
// The packets that an interface sees, as they come: only their headers. The file has the rest, for Wireshark.
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { Download, Play, Square } from 'lucide-vue-next'
import { api, canChange, config } from '../api'
import { locale, t, when } from '../i18n'
import { bytes, linkOf, links, useLinks } from '../links'
import { toastError } from '../toast'

useLinks()
const keep = 2000 // lines on the screen
const query = useRoute().query
const form = reactive({ device: '', a: '', b: '', protocol: '', port: '', minutes: 2, whole: false, console: false })
for (const k of ['a', 'b', 'protocol', 'port']) form[k] = query[k] || ''

const devices = computed(() => {
  const own = config.objects
    .filter((o) => o.kind === 'interface')
    .map((o) => [linkOf(o.data)?.name, o.name])
    .filter(([device]) => device)
  const rest = links.list.filter((l) => l.name !== 'lo' && !own.some(([d]) => d === l.name)).map((l) => [l.name, l.name])
  return [...own, ...rest]
})
const device = computed(() => form.device || devices.value.find((d) => d.includes(query.device))?.[0] || devices.value[0]?.[0] || '')
const deviceName = (d) => devices.value.find(([x]) => x === d)?.[1] || d
// what a definition is known by, to be chosen instead of typed
const known = computed(() =>
  config.objects
    .filter((o) => ['host', 'network'].includes(o.kind))
    .flatMap((o) => [o.data.ipv4, o.data.ipv6].filter(Boolean).map((address) => [address, o.name])),
)

const status = ref(null)
const packets = ref([])
const error = ref('')
const busy = ref(false)
let place = { id: 0, after: 0 }
let key = 0
let open = true
let timer
let turn = 0

async function follow() {
  const mine = ++turn
  clearTimeout(timer)
  let wait = 1000
  try {
    const page = await api('GET', `/capture/packets?id=${place.id}&after=${place.after}`, undefined, true)
    if (mine !== turn) return
    if (page.status.id !== place.id) packets.value = []
    place = { id: page.status.id, after: page.next }
    status.value = page.status
    if (page.packets.length) packets.value = [...packets.value, ...page.packets.map((p) => ({ ...p, key: ++key }))].slice(-keep)
    error.value = ''
    if (page.more) wait = 0
    else if (!page.status.running) wait = 5000
  } catch (e) {
    if (mine !== turn) return
    error.value = e.message
    wait = 5000
  }
  if (open) timer = setTimeout(follow, wait)
}
if (canChange()) onMounted(follow)
onUnmounted(() => ((open = false), turn++, clearTimeout(timer)))

async function run(method, body) {
  busy.value = true
  try {
    await api(method, '/capture', body)
    follow()
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}
const start = () =>
  run('POST', {
    device: device.value,
    hosts: [form.a, form.b].map((x) => x.trim()).filter(Boolean),
    protocol: form.protocol,
    port: Number(form.port) || 0,
    minutes: Number(form.minutes),
    whole: form.whole,
    console: form.console,
  })

const reasons = {
  time: 'It ended at its limit of time.',
  size: 'It ended at its limit of size.',
  stopped: 'It was stopped.',
  failed: 'It failed: {problem}',
}
const clock = (at) =>
  new Date(at / 1000).toLocaleTimeString(locale(), { hour12: false }) + '.' + String(Math.floor(at / 1000) % 1000).padStart(3, '0')
const end = (address, port) => (port ? (address.includes(':') ? `[${address}]:${port}` : `${address}:${port}`) : address)
</script>

<template>
  <section class="section fill">
    <p v-if="!canChange()" class="p-3 text-fg-muted">
      {{ t('Only administrators capture packets: they may have what other people wrote.') }}
    </p>
    <template v-else>
      <form class="flex flex-wrap items-end gap-x-3 gap-y-2 border-b border-line px-3 py-2" @submit.prevent="start">
        <label class="grid"
          >{{ t('Interface')
          }}<select :value="device" class="field max-w-64" @change="form.device = $event.target.value">
            <option v-for="[d, name] in devices" :key="d" :value="d">{{ name }}</option>
          </select></label
        >
        <label class="grid"
          >{{ t('Address or network') }}<input v-model="form.a" class="field w-52" list="known-addresses" placeholder="192.0.2.10"
        /></label>
        <label class="grid"
          >{{ t('Other end') }}<input v-model="form.b" class="field w-52" list="known-addresses" :placeholder="t('All')"
        /></label>
        <datalist id="known-addresses">
          <option v-for="[address, name] in known" :key="address + name" :value="address">{{ name }}</option>
        </datalist>
        <label class="grid"
          >{{ t('Protocol')
          }}<select v-model="form.protocol" class="field">
            <option value="">{{ t('All') }}</option>
            <option value="tcp">TCP</option>
            <option value="udp">UDP</option>
            <option value="icmp">ICMP</option>
            <option value="esp">ESP</option>
          </select></label
        >
        <label class="grid">{{ t('Port') }}<input v-model="form.port" type="number" min="1" max="65535" class="field w-24" /></label>
        <label class="grid"
          >{{ t('Minutes') }}<input v-model="form.minutes" type="number" min="1" max="10" required class="field w-20"
        /></label>
        <label class="flex h-8 items-center gap-2" :title="t('Without it, the first 128 bytes of each packet')"
          ><input v-model="form.whole" type="checkbox" />{{ t('Whole packets') }}</label
        >
        <label class="flex h-8 items-center gap-2"><input v-model="form.console" type="checkbox" />{{ t('Also this console') }}</label>
        <button v-if="status?.running" type="button" class="btn btn-icon" :disabled="busy" @click="run('DELETE')">
          <Square class="size-4" />{{ t('Stop the capture') }}
        </button>
        <button v-else type="submit" class="btn btn-main btn-icon" :disabled="busy || !device">
          <Play class="size-4" />{{ t('Start the capture') }}
        </button>
        <a v-if="status?.id && !status.running && status.size" class="btn btn-icon" href="/api/capture/file" download
          ><Download class="size-4" />{{ t('Download') }}</a
        >
      </form>
      <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
      <p v-if="status?.id" class="border-b border-line px-3 py-2 text-fg-muted" role="status">
        <b class="text-fg">{{ deviceName(status.capture.device) }}</b>, {{ when(Date.parse(status.started)) }}, {{ bytes(status.size) }}.
        <span v-if="status.running" class="text-ok">{{ t('Capturing…') }}</span>
        <span v-else :class="{ 'text-err': status.reason === 'failed' }">{{
          t(reasons[status.reason] || '', { problem: status.problem })
        }}</span>
        <span v-if="status.dropped" class="text-warn">
          {{ t('{n} packets were lost: the link has more than could be written.', { n: status.dropped }) }}</span
        >
        <template v-if="packets.length >= keep"> {{ t('The last {n} are shown; the file has them all.', { n: keep }) }}</template>
      </p>
      <div v-if="packets.length" class="scroller">
        <table class="list">
          <thead>
            <tr>
              <th>{{ t('Time') }}</th>
              <th>{{ t('Protocol') }}</th>
              <th>{{ t('Source') }}</th>
              <th>{{ t('Destination') }}</th>
              <th>{{ t('Information') }}</th>
              <th class="!text-right">{{ t('Bytes') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="p in packets" :key="p.key">
              <td class="whitespace-nowrap tabular-nums">{{ clock(p.at) }}</td>
              <td>{{ p.protocol }}</td>
              <td class="tabular-nums">{{ end(p.source || '', p.source_port) }}</td>
              <td class="tabular-nums">{{ end(p.target || '', p.target_port) }}</td>
              <td>{{ [p.vlan && `VLAN ${p.vlan}`, p.info].filter(Boolean).join(', ') }}</td>
              <td class="!text-right tabular-nums">{{ p.length }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else class="p-3 text-fg-muted">
        {{
          t(
            'One capture runs at a time and takes the place of the last one. It is deleted after a day. The same packet may be seen on two interfaces: before and after a tunnel or the translation of its address.',
          )
        }}
      </p>
    </template>
  </section>
</template>
