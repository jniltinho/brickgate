<script setup>
// Brings in the backup of an Astaro / Sophos UTM 9. The file stays in this page and goes along with each request: the
// server keeps nothing of it.
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { FileUp, TriangleAlert } from 'lucide-vue-next'
import { api, canChange, config, download, loadConfig } from '../api'
import { serverText, t, when } from '../i18n'
import { useList } from '../list'
import { toast } from '../toast'
import { allGroups, csv, groupOf, states } from '../utm'
import BusyIcon from '../components/BusyIcon.vue'
import ListTools from '../components/ListTools.vue'
import SortHead from '../components/SortHead.vue'
import ToggleSwitch from '../components/ToggleSwitch.vue'

const file = ref('')
const over = ref(false)
const plan = ref(null)
const base = ref(0)
const done = ref(false)
const busy = ref(false)
const problems = ref([])
const devices = ref([])
const options = reactive({ interfaces: false, off: false, cards: {}, links: {}, choices: {} })
const mine = computed(() => config.objects.filter((o) => o.kind === 'interface'))
onMounted(async () => {
  options.interfaces = !mine.value.length
  devices.value = (await api('GET', '/links').catch(() => [])).filter((l) => l.mac && !l.card)
})

function open(f) {
  over.value = false
  problems.value = []
  if (!f) return
  const r = new FileReader()
  r.onload = () => {
    file.value = r.result.split(',')[1] || ''
    look()
  }
  r.readAsDataURL(f)
}

let turn = 0
async function send(apply) {
  const mine = ++turn // an answer that comes after a later question is not shown
  busy.value = true
  problems.value = []
  try {
    const out = await api('POST', '/import', { file: file.value, options, base: base.value, apply })
    if (mine !== turn) return
    plan.value = out.plan
    if (apply) {
      done.value = true
      file.value = ''
      await loadConfig()
      toast(t('The backup was imported'))
      return
    }
    base.value = out.base
    for (const c of out.plan.conflicts) options.choices[c.ref] ||= { ...c.suggest }
  } catch (e) {
    if (mine !== turn) return
    problems.value = e.issues?.length ? e.issues.map((i) => (i.name ? `${i.name}: ${i.message}` : i.message)) : [e.message]
    if (e.status === 409) base.value = 0
  } finally {
    if (mine === turn) busy.value = false
  }
}
const look = () => send(false)
function again() {
  turn++
  plan.value = null
  file.value = ''
  done.value = busy.value = false
  problems.value = []
  Object.assign(options, { off: false, cards: {}, links: {}, choices: {} })
}

const group = ref('')
const state = ref('')
const all = computed(() =>
  (plan.value?.items || []).map((i) => {
    const notes = (i.notes || []).map(serverText)
    const of = groupOf(i.kind)
    return { id: i.ref, i, of, notes, sort: { ...i, of }, text: [i.name, i.detail, ...notes].join(' ').toLowerCase() }
  }),
)
const pages = useList(
  computed(() => all.value.filter((r) => (!group.value || r.of === group.value) && (!state.value || r.i.state === state.value))),
)
watch([group, state], () => (pages.state.page = 1))
const count = (s) => all.value.filter((r) => r.i.state === s).length
const rules = computed(() => all.value.filter((r) => r.i.kind === 'packetfilter/packetfilter' && r.i.position))
const active = computed(() => rules.value.filter((r) => r.i.enabled).length)
const undecided = computed(() => plan.value?.conflicts.some((c) => !c.decided))
const cardsLeft = computed(() => options.interfaces && plan.value?.cards.some((c) => !options.cards[c.ref]))
const actions = { keep: 'Keep the one that is here', replace: 'Replace the one that is here', rename: 'Import with another name' }

function report() {
  const head = ['Object', 'Type', 'State', 'Position', 'Active', 'Content', 'Notes'].map((h) => t(h))
  const lines = all.value.map((r) => [
    r.i.name,
    t(r.of),
    t(states[r.i.state].label),
    r.i.position || '',
    r.i.position ? t(r.i.enabled ? 'Yes' : 'No') : '',
    r.i.detail,
    r.notes.join('; '),
  ])
  download(new Blob([csv([head, ...lines])], { type: 'text/csv' }), 'utm-import.csv')
}
</script>

<template>
  <section v-if="!plan" class="section">
    <h2 class="section-title">{{ t('Import from UTM') }}</h2>
    <div class="setbox">
      <div class="p-4">
        <label
          class="dropbox"
          :class="{ over }"
          @dragover.prevent="over = canChange()"
          @dragleave="over = false"
          @drop.prevent="canChange() && open($event.dataTransfer.files[0])"
        >
          <BusyIcon v-if="busy" busy />
          <FileUp v-else class="size-8 text-accent" aria-hidden="true" />
          <span class="font-semibold">{{ t('Choose the backup of the UTM, or drop it here') }}</span>
          <span class="text-fg-muted">{{ t('A file .abf, without encryption') }}</span>
          <input
            type="file"
            class="sr-only"
            :aria-label="t('Backup file of the UTM')"
            :disabled="!canChange() || busy"
            @change="open($event.target.files[0])"
          />
        </label>
        <div v-if="problems.length" class="mt-3 text-err" role="alert">
          <p v-for="p in problems" :key="p">{{ p }}</p>
        </div>
      </div>
      <div class="setabout space-y-2">
        <p>{{ t('Definitions, services, interfaces, routes, firewall rules and NAT of an Astaro or Sophos UTM 9.') }}</p>
        <p>{{ t('In the UTM: Management, Backup/Restore, download a backup without encryption.') }}</p>
        <p>
          {{
            t(
              'That file has passwords and keys of the UTM. Nothing of them is read or kept here. Delete it from your computer after the import.',
            )
          }}
        </p>
        <p>{{ t('Nothing changes before you have seen what is imported.') }}</p>
      </div>
    </div>
  </section>

  <div v-else class="flex min-h-0 flex-1 flex-col gap-3">
    <section class="section">
      <h2 class="section-title">
        {{ done ? t('Result of the import') : t('What will be imported') }}
        <span class="ml-auto font-normal text-fg-muted">
          {{ t('UTM {version}, backup of {date}', { version: plan.version || '?', date: plan.taken ? when(plan.taken) : '?' }) }}
        </span>
      </h2>
      <dl class="flex flex-wrap items-center gap-x-10 gap-y-1 px-3 py-2">
        <div v-for="(s, id) in states" :key="id">
          <dt class="text-fg-muted">{{ t(s.label) }}</dt>
          <dd class="text-lg font-semibold tabular-nums" :class="s.tone">{{ count(id) }}</dd>
        </div>
        <div>
          <dt class="text-fg-muted">{{ t('Active firewall rules') }}</dt>
          <dd class="text-lg font-semibold tabular-nums">{{ active }} / {{ rules.length }}</dd>
        </div>
        <BusyIcon v-if="busy" busy />
      </dl>
      <ul class="space-y-1 px-3 pb-2">
        <li v-if="!plan.tested" class="flex gap-2 text-warn">
          <TriangleAlert class="mt-0.5 size-4 flex-none" />{{
            t('This version of the UTM was not tested. What is not recognised is not imported: look at the list with care.')
          }}
        </li>
        <li v-for="x in plan.exposed" :key="x.position" class="flex gap-2 text-warn">
          <TriangleAlert class="mt-0.5 size-4 flex-none" />{{
            t('Rule {n}, which blocks, arrives disabled. The rules after it that allow may let more through: {after}', {
              n: x.position,
              after: x.after.join(', '),
            })
          }}
        </li>
        <li class="text-fg-muted">
          {{ t('Here a rule to Any does not open the services of the firewall itself, and a rule that lost something arrives disabled.') }}
        </li>
      </ul>
      <template v-if="!done">
        <div class="grid grid-cols-2 gap-x-8 border-t border-line px-3 py-3">
          <div class="space-y-2">
            <div class="flex items-center gap-2">
              <ToggleSwitch
                :on="options.interfaces"
                :label="t('Import interfaces and routes')"
                @click="((options.interfaces = !options.interfaces), look())"
              />
              {{ t('Import interfaces and routes') }}
            </div>
            <div class="flex items-center gap-2">
              <ToggleSwitch :on="options.off" :label="t('Import every rule disabled')" @click="((options.off = !options.off), look())" />
              {{ t('Import every rule disabled') }}
            </div>
          </div>
          <div class="grid max-h-48 grid-cols-[minmax(0,1fr)_16rem] items-center gap-2 overflow-auto">
            <template v-if="options.interfaces">
              <template v-for="c in plan.cards" :key="c.ref">
                <label :for="'card-' + c.ref" class="truncate">{{ t('Card {name} of the UTM', { name: c.name }) }}</label>
                <select :id="'card-' + c.ref" v-model="options.cards[c.ref]" class="field" @change="look">
                  <option :value="undefined">{{ t('Not imported') }}</option>
                  <option v-for="l in devices" :key="l.name" :value="l.name">{{ l.name }} ({{ l.mac }})</option>
                </select>
              </template>
            </template>
            <template v-else>
              <template v-for="n in plan.interfaces" :key="n.ref">
                <label :for="'link-' + n.ref" class="truncate" :title="n.detail">{{ n.name }} ({{ n.detail }})</label>
                <select :id="'link-' + n.ref" v-model="options.links[n.ref]" class="field" @change="look">
                  <option :value="undefined">{{ t('None here') }}</option>
                  <option v-for="o in mine" :key="o.id" :value="o.id">{{ o.name }}</option>
                </select>
              </template>
            </template>
          </div>
        </div>
        <div v-if="plan.conflicts.length" class="max-h-60 overflow-auto border-t border-line">
          <table class="list">
            <thead>
              <tr>
                <th>{{ t('To be decided') }}</th>
                <th>{{ t('In the UTM') }}</th>
                <th>{{ t('Here') }}</th>
                <th class="w-64">{{ t('What to do') }}</th>
                <th class="w-64">{{ t('New name') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="c in plan.conflicts" :key="c.ref">
                <td class="font-semibold">{{ c.name }}</td>
                <td>{{ c.detail }}</td>
                <td>{{ c.existing }}</td>
                <td>
                  <select
                    v-model="options.choices[c.ref].do"
                    class="field w-full"
                    :aria-label="t('What to do with {name}', { name: c.name })"
                    @change="look"
                  >
                    <option v-for="o in c.options" :key="o" :value="o">{{ t(actions[o]) }}</option>
                  </select>
                </td>
                <td>
                  <input
                    v-if="options.choices[c.ref].do === 'rename'"
                    v-model="options.choices[c.ref].name"
                    class="field w-full"
                    maxlength="100"
                    :aria-label="t('New name of {name}', { name: c.name })"
                    @change="look"
                  />
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <div v-if="problems.length || plan.issues?.length" class="px-3 pb-2 text-err" role="alert">
        <p v-for="p in problems.slice(0, 8)" :key="p">{{ p }}</p>
        <p v-for="i in (plan.issues || []).slice(0, 8)" :key="i.object + i.field + i.message">
          <b v-if="i.name">{{ i.name }}: </b>{{ serverText(i.message) }}
        </p>
      </div>
      <footer class="setfoot items-center gap-2">
        <span v-if="cardsLeft" class="mr-auto text-warn">{{ t('Interfaces of a card without a choice are not imported.') }}</span>
        <button type="button" class="btn" @click="report">{{ t('Download the report') }}</button>
        <button type="button" class="btn" @click="again">{{ done ? t('Another file') : t('Cancel') }}</button>
        <template v-if="!done">
          <button v-if="undecided" type="button" class="btn btn-main" :disabled="busy" @click="look">{{ t('Use these decisions') }}</button>
          <button v-else type="button" class="btn btn-main btn-icon" :disabled="busy || !!plan.issues?.length" @click="send(true)">
            <BusyIcon :busy="busy" />{{ t('Import') }}
          </button>
        </template>
      </footer>
    </section>

    <section class="section fill">
      <ListTools :list="pages">
        <select v-model="group" class="field" :aria-label="t('Type')">
          <option value="">{{ t('All types') }}</option>
          <option v-for="g in allGroups" :key="g" :value="g">{{ t(g) }}</option>
        </select>
        <select v-model="state" class="field" :aria-label="t('State')">
          <option value="">{{ t('All states') }}</option>
          <option v-for="(s, id) in states" :key="id" :value="id">{{ t(s.label) }}</option>
        </select>
      </ListTools>
      <div class="scroller">
        <table class="list">
          <thead>
            <tr>
              <SortHead :list="pages" by="state">{{ t('State') }}</SortHead>
              <SortHead :list="pages" by="of">{{ t('Type') }}</SortHead>
              <SortHead :list="pages" by="position">{{ t('Position') }}</SortHead>
              <SortHead :list="pages" by="name">{{ t('Name') }}</SortHead>
              <th>{{ t('Content') }}</th>
              <th>{{ t('Notes') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in pages.shown.value" :key="r.id">
              <td class="whitespace-nowrap" :class="states[r.i.state].tone">
                <component :is="states[r.i.state].icon" class="mr-1 inline size-4" aria-hidden="true" />{{ t(states[r.i.state].label) }}
              </td>
              <td class="whitespace-nowrap">{{ t(r.of) }}</td>
              <td class="tabular-nums">
                {{ r.i.position || '' }}
                <span v-if="r.i.position && !r.i.enabled" class="text-fg-muted">[{{ t('Off') }}]</span>
              </td>
              <td class="font-semibold">{{ r.i.name }}</td>
              <td>{{ r.i.detail }}</td>
              <td class="text-fg-muted">
                <p v-for="n in r.notes" :key="n">{{ n }}</p>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="!pages.found.value.length" class="p-3 text-fg-muted">{{ t('Nothing found.') }}</p>
    </section>
  </div>
</template>
