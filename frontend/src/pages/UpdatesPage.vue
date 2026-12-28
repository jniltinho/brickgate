<script setup>
// The packages of Debian that have a newer version: chosen, installed, and followed while apt works.
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  Check,
  CircleCheck,
  CircleDashed,
  CircleX,
  Download,
  LoaderCircle,
  PackageOpen,
  RefreshCw,
  RotateCw,
  ShieldAlert,
  ShieldCheck,
  SquareTerminal,
} from 'lucide-vue-next'
import { api, canChange } from '../api'
import { t, when } from '../i18n'
import { bytes } from '../links'
import { useList } from '../list'
import { toastError } from '../toast'
import ChooseAll from '../components/ChooseAll.vue'
import ListTools from '../components/ListTools.vue'
import LoadingState from '../components/LoadingState.vue'
import SortHead from '../components/SortHead.vue'
import UpdateOutput from '../components/UpdateOutput.vue'
import ConfirmDialog from '../dialogs/ConfirmDialog.vue'

const st = ref(null)
const error = ref('')
const asking = ref(null) // { text, names } or { text, all }
const output = ref(false)
const ended = ref(0) // the job whose end was seen here

const job = computed(() => st.value?.job)
const running = computed(() => !!job.value?.running)
const installing = computed(() => running.value && !job.value.check)
const list = computed(() => st.value?.packages || [])
const security = computed(() => list.value.filter((p) => p.security))
const own = computed(() => list.value.find((p) => p.name === 'brickgate')) // a new version of this console
const failed = computed(() => !running.value && !!job.value?.code)
const done = computed(() => !running.value && ended.value === job.value?.id && !job.value?.check && !failed.value)

const rows = useList(
  computed(() =>
    list.value.map((p) => ({ id: p.name, p, fixed: !p.from, sort: p, text: `${p.name} ${p.summary} ${p.origin} ${p.to}`.toLowerCase() })),
  ),
)

let timer
let turn = 0
async function load() {
  const mine = ++turn
  clearTimeout(timer)
  try {
    const was = job.value
    const next = await api('GET', '/updates', undefined, true)
    if (mine !== turn) return
    if (was?.running && !next.job?.running) {
      if (!next.job?.code && was.packages?.some((p) => p.name === 'brickgate')) return location.reload() // this page is of the old version
      ended.value = was.id
    }
    st.value = next
    error.value = ''
  } catch (e) {
    if (mine !== turn) return
    error.value = installing.value && !e.status ? '' : e.message // the console starts again when it is updated
  }
  timer = setTimeout(load, running.value || !st.value?.ready ? 1000 : 10000)
}
onMounted(load)
onUnmounted(() => (turn++, clearTimeout(timer)))

async function start(path, body) {
  await api('POST', path, body)
  rows.chosen.clear()
  await load()
}
const look = () => start('/updates/check').catch(toastError)
const install = (names) => (asking.value = { names, list: names ? list.value.filter((p) => names.includes(p.name)) : list.value })
const size = (l) => bytes(l.reduce((n, p) => n + p.size, 0))
const origin = (p) => (p.security ? t('Debian security') : p.origin)

// what the page says first: [icon, colour, title]
const head = computed(() => {
  const n = list.value.length
  if (installing.value) return [PackageOpen, 'info', t('Installing updates')]
  if (running.value) return [RefreshCw, 'info', t('Looking for updates')]
  if (failed.value && !job.value.check)
    return [CircleX, 'err', job.value.code < 0 ? t('The installation was interrupted') : t('The installation failed')]
  if (!st.value.ready) return [RefreshCw, 'info', t('Reading the list of updates')] // the one that is here is of before
  if (security.value.length) return [ShieldAlert, 'err', t('Security updates to install: {n}', { n: security.value.length })]
  if (failed.value) return [CircleX, 'warn', t('The repositories could not be read')]
  if (done.value) return [CircleCheck, 'ok', t('The updates were installed')]
  if (n) return [Download, 'warn', t('Updates to install: {n}', { n })]
  if (!st.value.checked) return [CircleDashed, 'info', t('Nobody looked for updates yet')]
  return [ShieldCheck, 'ok', t('The system is up to date')]
})
const steps = computed(() => {
  const now = { download: 0, install: 1 }[job.value?.step] ?? 0
  return [t('Download'), t('Install'), t('Done')].map((label, i) => ({ label, state: i < now ? 'done' : i === now ? 'now' : '' }))
})
const states = computed(() => ({
  waiting: [CircleDashed, 'text-fg-muted', t('Waiting')],
  unpacking: [LoaderCircle, 'text-info', t('Unpacking')],
  configuring: [LoaderCircle, 'text-warn', t('Configuring')],
  done: [Check, 'text-ok', t('Installed')],
}))
</script>

<template>
  <section class="section fill">
    <LoadingState v-if="!st && !error" />
    <p v-if="error" class="border-b border-err bg-err-soft px-3 py-2 text-fg" role="alert">{{ error }}</p>
    <template v-if="st">
      <header class="update-head" :class="head[1]">
        <span class="update-sign" :class="{ alive: running || head[1] === 'err' }">
          <Transition name="sign" mode="out-in">
            <component
              :is="head[0]"
              :key="head[2]"
              class="size-8"
              :class="running && job.check && 'motion-safe:animate-spin'"
              aria-hidden="true"
            />
          </Transition>
        </span>
        <div class="min-w-0 flex-1">
          <h2 class="text-lg font-semibold text-fg-strong" role="status">{{ head[2] }}</h2>
          <p class="text-fg-muted">
            {{ st.checked ? t('Last check: {at}.', { at: when(Date.parse(st.checked)) }) : t('No check worked yet.') }}
            <template v-if="list.length && st.ready && !running"> {{ t('To download: {size}.', { size: size(list) }) }}</template>
          </p>
          <p v-if="failed" class="[overflow-wrap:anywhere]">
            {{ job.problem }}
            <template v-if="job.check">{{ t('Does this firewall reach the Internet, and does it have name servers?') }}</template>
            <template v-else-if="job.code < 0">{{ t('Install again: it finishes what was left in the middle.') }}</template>
          </p>
          <p v-if="st.problem" class="text-err">{{ st.problem }}</p>
        </div>
        <div v-if="canChange() && st.ready && !running" class="flex flex-none gap-2">
          <button type="button" class="btn btn-icon" @click="look"><RefreshCw class="size-4" />{{ t('Check now') }}</button>
          <button
            v-if="security.length && security.length < list.length"
            type="button"
            class="btn btn-danger btn-icon"
            @click="install(security.filter((p) => p.from).map((p) => p.name))"
          >
            <ShieldAlert class="size-4" />{{ t('Install those of security') }}
          </button>
          <button
            v-if="list.length || (failed && !job.check)"
            type="button"
            class="btn btn-icon"
            :class="security.length && security.length === list.length ? 'btn-danger' : 'btn-main'"
            @click="install()"
          >
            <Download class="size-4" />{{ t('Install all') }}
          </button>
        </div>
      </header>

      <div v-if="running" class="border-b border-line px-3 py-3">
        <ol v-if="installing" class="update-steps">
          <li v-for="s in steps" :key="s.label" :class="s.state" :aria-current="s.state === 'now' ? 'step' : undefined">
            <span><Check v-if="s.state === 'done'" class="size-3.5" aria-hidden="true" /></span>{{ s.label }}
          </li>
        </ol>
        <div class="flex items-center gap-3">
          <div
            class="update-bar"
            role="progressbar"
            :aria-label="head[2]"
            aria-valuemin="0"
            aria-valuemax="100"
            :aria-valuenow="Math.round(job.percent)"
          >
            <i :style="{ width: `${Math.max(job.percent, 2)}%` }" />
          </div>
          <b class="w-12 text-right text-base tabular-nums">{{ Math.round(job.percent) }}%</b>
        </div>
        <p v-if="installing" class="mt-1 text-fg-muted">
          {{ t('It goes on when this page is closed. Do not turn the machine off.') }}
        </p>
      </div>

      <div v-if="own && st.ready && !running" class="flex items-center gap-3 border-b border-line px-3 py-2.5">
        <img src="/favicon.svg" alt="" class="size-8" />
        <p class="min-w-0 flex-1">
          <b class="text-fg-strong">{{ t('BrickGate {version} is available', { version: own.to }) }}</b>
          <br />
          {{ t('This firewall has {version}.', { version: own.from }) }}
          <a :href="`https://github.com/jniltinho/brickgate/releases/tag/v${own.to}`" target="_blank" rel="noreferrer">{{
            t('What is new')
          }}</a>
        </p>
        <button v-if="canChange()" type="button" class="btn btn-main btn-icon" @click="install(['brickgate'])">
          <Download class="size-4" />{{ t('Update BrickGate') }}
        </button>
      </div>

      <p v-if="st.restart.length && !running" class="flex items-start gap-2 border-b border-line bg-warn-soft px-3 py-2 text-fg">
        <RotateCw class="mt-0.5 size-4 flex-none text-warn" aria-hidden="true" />
        <span class="min-w-0">
          <b>{{ t('Restart the machine when it suits you.') }}</b>
          {{ t('Until then these run the version from before an update:') }}
          {{ st.restart.map((x) => (x === 'kernel' ? t('the kernel') : x)).join(', ') }}
        </span>
      </p>

      <div v-if="installing" class="scroller">
        <table class="list">
          <thead>
            <tr>
              <th class="w-40">{{ t('State') }}</th>
              <th>{{ t('Package') }}</th>
              <th>{{ t('Version') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="p in job.packages" :key="p.name" class="update-row" :class="p.state">
              <td :class="states[p.state][1]">
                <span class="flex items-center gap-2 whitespace-nowrap">
                  <component
                    :is="states[p.state][0]"
                    class="size-4"
                    :class="['unpacking', 'configuring'].includes(p.state) && 'motion-safe:animate-spin'"
                    aria-hidden="true"
                  />{{ states[p.state][2] }}
                </span>
              </td>
              <td class="font-semibold">{{ p.name }}</td>
              <td class="[overflow-wrap:anywhere]">{{ p.to }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <LoadingState v-else-if="!st.ready" />
      <template v-else-if="list.length">
        <ListTools :list="rows">
          <button
            v-if="canChange()"
            type="button"
            class="btn btn-icon"
            :disabled="!rows.chosen.size || running"
            @click="install([...rows.chosen])"
          >
            <Download class="size-4" />{{ t('Install the chosen ones ({n})', { n: rows.chosen.size }) }}
          </button>
        </ListTools>
        <div class="scroller">
          <table class="list">
            <thead>
              <tr>
                <ChooseAll v-if="canChange()" :list="rows" />
                <SortHead :list="rows" by="name">{{ t('Package') }}</SortHead>
                <SortHead :list="rows" by="origin">{{ t('From') }}</SortHead>
                <th>{{ t('Installed version') }}</th>
                <th>{{ t('New version') }}</th>
                <SortHead :list="rows" by="size">{{ t('Size') }}</SortHead>
              </tr>
            </thead>
            <tbody>
              <tr v-for="{ p } in rows.shown.value" :key="p.name" :class="{ 'row-chosen': rows.chosen.has(p.name) }">
                <td v-if="canChange()" class="!pr-0">
                  <input
                    v-if="p.from"
                    type="checkbox"
                    class="size-4 align-middle"
                    :checked="rows.chosen.has(p.name)"
                    :aria-label="t('Choose {name}', { name: p.name })"
                    @change="$event.target.checked ? rows.chosen.add(p.name) : rows.chosen.delete(p.name)"
                  />
                </td>
                <td>
                  <b>{{ p.name }}</b>
                  <div class="text-fg-muted">{{ p.summary }}</div>
                </td>
                <td class="whitespace-nowrap">
                  <span v-if="p.security" class="update-tag"><ShieldAlert class="size-3.5" aria-hidden="true" />{{ origin(p) }}</span>
                  <template v-else>{{ origin(p) }}</template>
                </td>
                <td class="[overflow-wrap:anywhere]">{{ p.from || t('new, another one needs it') }}</td>
                <td class="[overflow-wrap:anywhere]">{{ p.to }}</td>
                <td class="whitespace-nowrap tabular-nums">{{ bytes(p.size) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <p v-if="st.held && !running" class="border-t border-line px-3 py-2 text-fg-muted">
        {{
          t('Held back, because they would remove another package: {n}. Install them at the machine, with apt full-upgrade.', {
            n: st.held,
          })
        }}
      </p>
      <template v-if="job">
        <button type="button" class="fold px-3" :aria-expanded="output" @click="output = !output">
          <SquareTerminal class="size-4" aria-hidden="true" />{{ output ? t('Hide the output') : t('Show the output') }}
        </button>
        <UpdateOutput v-if="output" :key="job.id" :job="job" />
      </template>
    </template>
    <ConfirmDialog
      v-if="asking"
      :title="t('Install updates')"
      :confirm="t('Install')"
      :action="() => start('/updates/install', asking.names ? { packages: asking.names } : { all: true })"
      @close="asking = null"
    >
      <p>
        {{ t('Packages: {n}, to download: {size}.', { n: asking.list.length, size: size(asking.list) }) }}
        {{ t('What they need comes with them. Nothing is removed.') }}
      </p>
      <p>{{ t('The rules stay in place. A service that is updated, such as the VPN, may stop for a moment.') }}</p>
      <p>{{ t('The machine does not restart by itself.') }}</p>
    </ConfirmDialog>
  </section>
</template>
