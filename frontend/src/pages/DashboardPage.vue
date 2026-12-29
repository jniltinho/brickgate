<script setup>
// The state of the firewall now, what needs attention, and how the last hour, day or week was.
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { CircleCheck, CircleMinus, CircleX, ShieldAlert, TriangleAlert } from 'lucide-vue-next'
import { api, config, session } from '../api'
import { serverText, t, when } from '../i18n'
import { bits, bytes, number } from '../links'
import LinkState from '../components/LinkState.vue'
import TimeChart from '../components/TimeChart.vue'
import UplinkTable from '../components/UplinkTable.vue'

const now = ref(null)
const chart = ref(null)
const error = ref('')
const period = ref('hour')
const device = ref('')
const allWarnings = ref(false)
const urgent = computed(() => now.value.warnings.some((w) => w.urgent)) // they come first

const percent = (n) => `${number(n)}%`
const rate = (n) => `${number(n)}/s`

async function ask(set, path) {
  try {
    set(await api('GET', path, undefined, true))
    error.value = ''
  } catch (e) {
    error.value = e.message
  }
}
const loadNow = () => ask((x) => (now.value = x), '/status')
function loadChart() {
  const wanted = period.value
  return ask((x) => wanted === period.value && (chart.value = { ...x, period: wanted }), `/charts/${wanted}`)
}
let timers = []
onMounted(() => {
  loadNow()
  loadChart()
  timers = [setInterval(loadNow, 5000), setInterval(loadChart, 60000)]
})
onUnmounted(() => timers.forEach(clearInterval))
watch(period, loadChart)

const uptime = computed(() => {
  const s = now.value?.uptime || 0
  return t('{d} days, {h} h {m} min', { d: Math.floor(s / 86400), h: Math.floor((s / 3600) % 24), m: Math.floor((s / 60) % 60) })
})
const facts = computed(() => [
  [t('Host name'), now.value.hostname],
  [t('Version'), session.account.version],
  [t('Operating system'), now.value.system],
  [t('Running for'), uptime.value],
  [t('Last change'), config.revision.number ? `${when(config.revision.at)} — ${config.revision.author}` : '—'],
  [t('Allowed packets today'), number(now.value.allowed)],
  [t('Blocked packets today'), number(now.value.blocked)],
  [t('VPN clients'), now.value.clients],
])
const meters = computed(() => {
  const part = ([used, all]) => (all ? (100 * used) / all : 0)
  const of = ([used, all]) => t('{used} of {all}', { used: bytes(used), all: bytes(all) })
  return [
    [t('CPU'), now.value.cpu, ''],
    [t('Memory'), part(now.value.memory), of(now.value.memory)],
    [t('Disk'), part(now.value.disk), of(now.value.disk)],
  ]
})
// an interface by its name; a device without one is shown too
const nameOf = (l) =>
  config.objects.find((o) => o.kind === 'interface' && o.data.device === (l.card || l.name) && (o.data.vlan || 0) === (l.tag || 0))?.name
const servers = { 'tun-ga0': 'OpenVPN', 'wg-ga0': 'WireGuard' }
const links = computed(() => (now.value?.links || []).filter((l) => l.mac || servers[l.name] || nameOf(l)))

const times = computed(() =>
  chart.value ? Array.from({ length: Math.ceil(count()) }, (_, i) => chart.value.from + i * chart.value.step) : [],
)
const count = () => ({ hour: 60, day: 288, week: 336 })[chart.value.period]
const parts = computed(() => new Map((chart.value?.points || []).map((p) => [p.at, p])))
const values = (get) => times.value.map((at) => (parts.value.has(at) ? get(parts.value.get(at)) : null))
const devices = computed(() => {
  const seen = new Set((chart.value?.points || []).flatMap((p) => Object.keys(p.traffic)))
  return links.value.filter((l) => seen.has(l.name)).map((l) => [l.name, nameOf(l) ? `${nameOf(l)} (${l.name})` : l.name])
})
watch(devices, (list) => {
  if (list.length && !list.some(([d]) => d === device.value)) {
    // the way to the Internet says the most
    device.value = links.value.find((l) => l.gateways?.length && list.some(([d]) => d === l.name))?.name || list[0][0]
  }
})
const traffic = computed(() => [
  { label: t('Received'), values: values((p) => p.traffic[device.value]?.[0] ?? null) },
  { label: t('Sent'), values: values((p) => p.traffic[device.value]?.[1] ?? null) },
])
const packets = computed(() => [
  { label: t('Allowed'), values: values((p) => p.allowed) },
  { label: t('Blocked'), values: values((p) => p.blocked) },
])
const machine = computed(() => [
  { label: t('CPU'), values: values((p) => p.cpu) },
  { label: t('Memory'), values: values((p) => p.memory) },
])
const clients = computed(() => [{ label: t('VPN clients'), values: values((p) => p.clients) }])
const states = {
  active: [CircleCheck, 'text-ok', 'Active'],
  failed: [CircleX, 'text-err', 'Failed'],
  off: [CircleMinus, 'text-fg-muted', 'Off'],
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-3">
    <p v-if="error" class="rounded-(--radius) border border-err bg-err-soft px-3 py-2 text-fg" role="alert">{{ error }}</p>
    <template v-if="now">
      <div
        v-if="now.warnings.length"
        class="flex flex-none items-start gap-3 rounded-(--radius) border px-3 py-1.5 text-fg"
        :class="urgent ? 'border-err bg-err-soft' : 'border-warn bg-warn-soft'"
      >
        <ShieldAlert v-if="urgent" class="mt-0.5 size-4 flex-none text-err motion-safe:animate-pulse" aria-hidden="true" />
        <TriangleAlert v-else class="mt-0.5 size-4 flex-none text-warn" aria-hidden="true" />
        <!-- whole lines only: two, and the others when asked for -->
        <ul class="min-w-0 flex-1 space-y-0.5 overflow-auto" :class="{ 'max-h-40': allWarnings }" role="status">
          <li v-for="w in allWarnings ? now.warnings : now.warnings.slice(0, 2)" :key="w.message" class="flex items-baseline gap-2">
            <span class="truncate" :class="{ 'font-semibold text-err': w.urgent }" :title="serverText(w.message)">{{
              serverText(w.message)
            }}</span>
            <RouterLink v-if="w.page" :to="w.page" class="linkbtn flex-none">{{ t('Open') }}</RouterLink>
          </li>
        </ul>
        <button
          v-if="now.warnings.length > 2"
          type="button"
          class="linkbtn flex-none"
          :aria-expanded="allWarnings"
          @click="allWarnings = !allWarnings"
        >
          {{ allWarnings ? t('Show less') : t('Show all {n}', { n: now.warnings.length }) }}
        </button>
      </div>
      <!-- the charts take the height that is left: the whole page fits the window -->
      <div class="grid flex-none grid-cols-4 gap-3">
        <section class="section">
          <h2 class="section-title">{{ t('This firewall') }}</h2>
          <dl class="grid grid-cols-[11rem_1fr] gap-y-1 px-3 py-2">
            <template v-for="[label, value] in facts" :key="label">
              <dt class="text-fg-muted">{{ label }}</dt>
              <dd>{{ value }}</dd>
            </template>
          </dl>
        </section>
        <div class="flex flex-col gap-3">
          <section class="section">
            <h2 class="section-title">{{ t('Resources') }}</h2>
            <dl class="grid grid-cols-[5rem_1fr_auto_3rem] items-center gap-x-2 gap-y-1 px-3 py-2">
              <template v-for="[label, value, detail] in meters" :key="label">
                <dt class="text-fg-muted">{{ label }}</dt>
                <dd>
                  <span class="block h-2 overflow-hidden rounded-(--radius) bg-surface-2 outline outline-line-strong">
                    <span
                      class="block h-full"
                      :class="value > 90 ? 'bg-err' : 'bg-action'"
                      :style="{ width: Math.min(value, 100) + '%' }"
                    />
                  </span>
                </dd>
                <dd class="whitespace-nowrap text-fg-muted">{{ detail }}</dd>
                <dd class="text-right font-semibold">{{ percent(value) }}</dd>
              </template>
            </dl>
          </section>
          <section v-if="now.features.length" class="section flex-1">
            <h2 class="section-title">{{ t('Features') }}</h2>
            <ul>
              <li v-for="f in now.features" :key="f.name" class="flex items-center gap-2 border-b border-line px-3 py-1 last:border-0">
                <component :is="states[f.state][0]" class="size-4" :class="states[f.state][1]" aria-hidden="true" />
                <span class="w-48">{{ t(f.name) }}</span>
                <b :class="states[f.state][1]">{{ t(states[f.state][2]) }}</b>
                <span v-if="f.problem" class="text-err">{{ serverText(f.problem) }}</span>
              </li>
            </ul>
          </section>
        </div>
        <div class="col-span-2 flex flex-col gap-3 [contain:size]">
          <section class="section fill min-h-24 flex-1">
            <h2 class="section-title">{{ t('Interfaces') }}</h2>
            <div v-if="links.length" class="scroller">
              <table class="list">
                <thead>
                  <tr>
                    <th>{{ t('Interface') }}</th>
                    <th>{{ t('Network card') }}</th>
                    <th>{{ t('State') }}</th>
                    <th class="!text-right">{{ t('Receiving') }}</th>
                    <th class="!text-right">{{ t('Sending') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="l in links" :key="l.name">
                    <td class="font-semibold">{{ nameOf(l) || servers[l.name] || '—' }}</td>
                    <td>{{ l.tag ? `${l.card} (VLAN ${l.tag})` : l.name }}</td>
                    <td><LinkState :link="l" /></td>
                    <td class="!text-right tabular-nums">{{ bits(l.in) }}</td>
                    <td class="!text-right tabular-nums">{{ bits(l.out) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p v-else class="p-3 text-fg-muted">{{ t('The cards are shown when the agent of the firewall is running.') }}</p>
          </section>
          <section v-if="now.uplinks?.length" class="section fill !flex-initial" :aria-label="t('Uplinks')">
            <h2 class="section-title">{{ t('Uplinks') }}</h2>
            <div class="scroller"><UplinkTable :uplinks="now.uplinks" /></div>
          </section>
        </div>
      </div>
      <div class="flex min-h-0 flex-1 flex-col">
        <div class="tabs" role="group" :aria-label="t('Period')">
          <button
            v-for="[id, label] in [
              ['hour', t('Last hour')],
              ['day', t('Last day')],
              ['week', t('Last week')],
            ]"
            :key="id"
            type="button"
            class="tab"
            :class="{ on: period === id }"
            :aria-pressed="period === id"
            @click="period = id"
          >
            {{ label }}
          </button>
        </div>
        <div class="folder grid min-h-80 flex-1 grid-cols-2 grid-rows-2 gap-3">
          <TimeChart :of="chart?.period + device" :title="t('Traffic')" :times="times" :series="traffic" :format="bits">
            <select v-if="devices.length" v-model="device" class="field font-normal" :aria-label="t('Interface')">
              <option v-for="[id, label] in devices" :key="id" :value="id">{{ label }}</option>
            </select>
          </TimeChart>
          <TimeChart :of="chart?.period" :title="t('Packets')" :times="times" :series="packets" :format="rate" />
          <TimeChart :of="chart?.period" :title="t('CPU and memory')" :times="times" :series="machine" :format="percent" :max="100" />
          <TimeChart :of="chart?.period" :title="t('VPN clients')" :times="times" :series="clients" :format="number" />
        </div>
      </div>
    </template>
  </div>
</template>
