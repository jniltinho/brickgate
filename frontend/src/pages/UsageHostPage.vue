<script setup>
// One host: what it does now, what ntopng found about it, and its history. Each look at a host is in the access log.
import { computed, ref, watch } from 'vue'
import { api } from '../api'
import { countryName } from '../countries'
import { serverText, t, when } from '../i18n'
import { bytes } from '../links'
import { useList } from '../list'
import { every, toLog, usage, useUsage } from '../usage'
import CountryFlag from '../components/CountryFlag.vue'
import FlowTable, { flowRows } from '../components/FlowTable.vue'
import ListTools from '../components/ListTools.vue'
import LoadingState from '../components/LoadingState.vue'
import UsageBar from '../components/UsageBar.vue'
import UsageHead from '../components/UsageHead.vue'
import UsageHistory from '../components/UsageHistory.vue'

const { chosen, set, route } = useUsage()
const address = computed(() => route.query.address || '')
const typed = ref(address.value)
const view = computed(() => route.query.view || 'now')
const host = ref(null)
const flows = ref([])
const error = ref('')
const list = useList(computed(() => flowRows(flows.value)))
let asked = 0
async function load() {
  if (!address.value || !chosen.value || usage.state !== 'active') return
  const n = ++asked
  try {
    const of = `/usage/${chosen.value}`
    const one = await api('GET', `${of}/hosts/${encodeURIComponent(address.value)}`, undefined, true)
    const open = one.active ? await api('GET', `${of}/flows?host=${encodeURIComponent(address.value)}`, undefined, true) : { list: [] }
    if (n !== asked) return
    host.value = one
    flows.value = open.list
    error.value = ''
  } catch (e) {
    if (n !== asked) return
    host.value = null
    flows.value = []
    error.value = e.message
  }
}
every(5000, load)
watch([address, chosen, () => usage.state], ([a, i], [b, j]) => {
  typed.value = a
  if (a !== b || i !== j) host.value = null
  load()
})
const views = [
  ['now', 'Now'],
  ['alerts', 'Alerts'],
  ['history', 'History'],
]
const sum = (x) => x.sent + x.received
const most = computed(() => Math.max(1, ...(host.value?.applications || []).map(sum)))
const tone = (s) => (['error', 'critical', 'emergency'].includes(s) ? 'text-err' : s === 'warning' ? 'text-warn' : '')
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-3">
    <section class="section">
      <UsageHead :chosen="chosen" @choose="set({ interface: $event })" />
      <form class="flex flex-wrap items-center gap-3 px-3 py-2" @submit.prevent="set({ address: typed.trim() })">
        <label class="flex items-center gap-2"
          >{{ t('Address') }}<input v-model="typed" class="field w-64" placeholder="192.0.2.10" required
        /></label>
        <button type="submit" class="btn btn-main">{{ t('Show') }}</button>
        <template v-if="address">
          <CountryFlag v-if="host?.country" :code="host.country" />
          <b v-if="host" class="text-lg">{{ host.name || host.address }}</b>
          <span v-if="host?.country">{{ countryName(host.country) }}</span>
          <span v-if="host && !host.active" class="text-fg-muted">{{ t('It has no traffic now.') }}</span>
          <span v-if="host?.active" class="tabular-nums text-fg-muted">{{
            t('sent {a}, received {b} since it appeared', { a: bytes(host.sent), b: bytes(host.received) })
          }}</span>
          <RouterLink :to="toLog(address)" class="linkbtn ml-auto">{{ t('Firewall log of {name}', { name: address }) }}</RouterLink>
        </template>
      </form>
      <p v-if="error" class="px-3 pb-2 text-err" role="alert">{{ error }}</p>
    </section>
    <p v-if="!address" class="text-fg-muted">
      {{ t('Type an address, or choose a host in another list. Each look at a host is written in the access log.') }}
    </p>
    <div v-else class="flex min-h-0 flex-1 flex-col">
      <nav class="tabs" :aria-label="t('Parts of the host')">
        <button
          v-for="[id, label] in views"
          :key="id"
          type="button"
          class="tab"
          :class="{ on: view === id }"
          :aria-current="view === id"
          @click="set({ view: id })"
        >
          {{ t(label) }}
        </button>
      </nav>
      <div class="folder flex min-h-0 flex-1 flex-col">
        <LoadingState v-if="view !== 'history' && !host && !error && ['active', 'starting'].includes(usage.state)" />
        <div v-else-if="view === 'now' && host" class="pair-of-lists">
          <section class="section fill">
            <h2 class="section-title">{{ t('Applications') }}</h2>
            <div class="scroller">
              <table class="list">
                <thead>
                  <tr>
                    <th>{{ t('Application') }}</th>
                    <th>{{ t('Bytes') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="a in host.applications" :key="a.name">
                    <td>{{ a.name }}</td>
                    <td class="w-36">
                      <UsageBar :part="sum(a) / most">{{ bytes(sum(a)) }}</UsageBar>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p v-if="!host.applications.length" class="p-3 text-fg-muted">{{ t('Nothing found.') }}</p>
          </section>
          <section class="section fill">
            <ListTools :list="list" :title="t('Flows')" />
            <div class="scroller"><FlowTable :list="list" :inter="chosen" /></div>
            <p v-if="!list.found.value.length" class="p-3 text-fg-muted">{{ t('It has no open flow.') }}</p>
          </section>
        </div>
        <section v-else-if="view === 'alerts' && host" class="section fill">
          <div class="scroller">
            <table v-if="host.alerts.length" class="list">
              <thead>
                <tr>
                  <th>{{ t('Date') }}</th>
                  <th>{{ t('Severity') }}</th>
                  <th>{{ t('Alert') }}</th>
                  <th>{{ t('Other end') }}</th>
                  <th>{{ t('Application') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(a, i) in host.alerts" :key="i">
                  <td class="whitespace-nowrap">{{ when(a.at * 1000) }}</td>
                  <td class="font-semibold" :class="tone(a.severity)">{{ serverText(a.severity) }}</td>
                  <td>
                    <b>{{ a.name }}</b>
                    <div class="break-all text-fg-muted">{{ a.text }}</div>
                  </td>
                  <td>{{ a.with }}</td>
                  <td>{{ a.application }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-if="!host.alerts.length" class="p-3 text-fg-muted">{{ t('No alert since ntopng started.') }}</p>
        </section>
        <UsageHistory
          v-else-if="view === 'history'"
          :inter="chosen"
          :host="address"
          :period="route.query.period"
          :from="route.query.from"
          :to="route.query.to"
          :application="route.query.application"
          @choose="set"
        />
      </div>
    </div>
  </div>
</template>
