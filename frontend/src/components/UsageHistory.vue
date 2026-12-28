<script setup>
// The history of an interface, or of one host of it: a chart, hosts and applications of some days.
import { computed, reactive, ref, watch } from 'vue'
import { Trash2 } from 'lucide-vue-next'
import { api, canChange } from '../api'
import { t } from '../i18n'
import { bytes } from '../links'
import { toast } from '../toast'
import { daysOf, usage } from '../usage'
import ConfirmDialog from '../dialogs/ConfirmDialog.vue'
import HostLink from './HostLink.vue'
import LoadingState from './LoadingState.vue'
import TimeChart from './TimeChart.vue'
import UsageBar from './UsageBar.vue'

const props = defineProps({ inter: String, host: String, period: String, from: String, to: String, application: String })
const emit = defineEmits(['choose'])
const periods = [
  ['today', 'Today'],
  ['yesterday', 'Yesterday'],
  ['week', 'Last 7 days'],
  ['month', 'Last 31 days'],
  ['days', 'Chosen days'],
]
const history = ref(null)
const error = ref('')
const deleting = ref('')
const chosen = computed(() => daysOf(props.period || 'today', usage.zone) || [props.from, props.to])
const form = reactive({ from: chosen.value[0] || '', to: chosen.value[1] || '' })
let asked = 0
async function load() {
  if (!props.inter) return
  const n = ++asked
  const [from, to] = chosen.value
  const q = new URLSearchParams(Object.entries({ from, to, host: props.host, application: props.application }).filter(([, v]) => v))
  try {
    const x = await api('GET', `/usage/${props.inter}/history?${q}`)
    if (n !== asked) return
    x.points = x.points.filter((p) => p.at <= Date.now()) // the hours to come are not hours without traffic
    history.value = { ...x, key: q.toString() }
    error.value = ''
  } catch (e) {
    if (n !== asked) return
    history.value = null
    error.value = e.message
  }
}
watch(
  () => JSON.stringify([props.inter, props.host, props.application, chosen.value]),
  () => {
    ;[form.from, form.to] = chosen.value
    load()
  },
  { immediate: true },
)
function choose(period) {
  emit('choose', period === 'days' ? { period, ...form } : { period, from: '', to: '' })
}
const times = computed(() => history.value.points.map((p) => p.at))
const series = computed(() => [
  { label: t('Received'), values: history.value.points.map((p) => p.received) },
  { label: t('Sent'), values: history.value.points.map((p) => p.sent) },
])
const sum = (x) => x.sent + x.received
const largest = (l) => Math.max(1, ...l.map(sum))
async function forget() {
  await api('DELETE', `/usage/hosts/${deleting.value}`)
  toast(t('The history of {name} was deleted', { name: deleting.value }))
  load()
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-3">
    <form class="flex flex-wrap items-center gap-2" @submit.prevent="choose('days')">
      <select class="field" :value="period || 'today'" :aria-label="t('Period')" @change="choose($event.target.value)">
        <option v-for="[id, label] in periods" :key="id" :value="id">{{ t(label) }}</option>
      </select>
      <template v-if="period === 'days'">
        <label>{{ t('From') }} <input v-model="form.from" type="date" class="field" required /></label>
        <label>{{ t('to') }} <input v-model="form.to" type="date" class="field" required /></label>
        <button type="submit" class="btn btn-main">{{ t('Show') }}</button>
      </template>
      <button v-if="application" type="button" class="btn" @click="emit('choose', { application: '' })">
        {{ t('Only {name}: show everything', { name: application }) }}
      </button>
      <span class="ml-auto text-fg-muted">{{ t('In the time zone of the firewall: {zone}', { zone: usage.zone || 'UTC' }) }}</span>
    </form>
    <p v-if="error" class="text-err" role="alert">{{ error }}</p>
    <LoadingState v-if="!history && !error && inter" />
    <template v-if="history">
      <TimeChart
        class="h-64 flex-none"
        :of="history.key"
        :title="history.step === 'day' ? t('Traffic by day') : t('Traffic by hour')"
        :times="times"
        :series="series"
        :format="bytes"
        :zone="history.zone"
      />
      <div class="grid min-h-0 flex-1 items-start gap-3" :class="host ? '' : 'grid-cols-2'">
        <section v-if="!host" class="section fill max-h-full">
          <h2 class="section-title">{{ t('Hosts') }}</h2>
          <div class="scroller">
            <table class="list">
              <thead>
                <tr>
                  <th>{{ t('Host') }}</th>
                  <th>{{ t('Total') }}</th>
                  <th>{{ t('Sent') }}</th>
                  <th>{{ t('Received') }}</th>
                  <th v-if="canChange()" class="w-10" />
                </tr>
              </thead>
              <tbody>
                <tr v-for="h in history.hosts" :key="h.address || 'others'">
                  <td>
                    <HostLink v-if="h.address" :address="h.address" :name="h.name" :inter="inter" />
                    <template v-else>{{ t('The others') }}</template>
                  </td>
                  <td class="w-36">
                    <UsageBar :part="sum(h) / largest(history.hosts)">{{ bytes(sum(h)) }}</UsageBar>
                  </td>
                  <td class="tabular-nums">{{ bytes(h.sent) }}</td>
                  <td class="tabular-nums">{{ bytes(h.received) }}</td>
                  <td v-if="canChange()">
                    <button
                      v-if="h.address"
                      type="button"
                      class="text-err"
                      :title="t('Delete the history of {name}', { name: h.address })"
                      :aria-label="t('Delete the history of {name}', { name: h.address })"
                      @click="deleting = h.address"
                    >
                      <Trash2 class="size-4" />
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-if="!history.hosts.length" class="p-3 text-fg-muted">{{ t('No measure in this period yet.') }}</p>
        </section>
        <section class="section fill max-h-full">
          <header class="section-title flex items-center gap-4">
            <h2>{{ t('Applications') }}</h2>
            <button v-if="host && canChange()" type="button" class="linkbtn ml-auto font-normal" @click="deleting = host">
              {{ t('Delete the history of {name}', { name: host }) }}
            </button>
          </header>
          <div class="scroller">
            <table class="list">
              <thead>
                <tr>
                  <th>{{ t('Application') }}</th>
                  <th>{{ t('Total') }}</th>
                  <th>{{ t('Sent') }}</th>
                  <th>{{ t('Received') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="a in history.applications" :key="a.name">
                  <td>
                    <button v-if="a.name" type="button" class="linkbtn" @click="emit('choose', { application: a.name })">
                      {{ a.name }}
                    </button>
                    <template v-else>{{ t('The others') }}</template>
                  </td>
                  <td class="w-36">
                    <UsageBar :part="sum(a) / largest(history.applications)">{{ bytes(sum(a)) }}</UsageBar>
                  </td>
                  <td class="tabular-nums">{{ bytes(a.sent) }}</td>
                  <td class="tabular-nums">{{ bytes(a.received) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </div>
    </template>
    <ConfirmDialog
      v-if="deleting"
      :title="t('Delete the history of {name}?', { name: deleting })"
      :confirm="t('Delete')"
      danger
      :action="forget"
      @close="deleting = ''"
    >
      <p>{{ t('Its totals of every hour and interface are deleted, and cannot come back. It is still measured from now on.') }}</p>
    </ConfirmDialog>
  </div>
</template>
