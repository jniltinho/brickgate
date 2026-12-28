<script setup>
// The list of one kind: interfaces, routes, firewall rules, translations. Kinds with an order are moved by dragging
// their handle or by typing the position.
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Copy, FileDown, FileUp, GripVertical, KeyRound, Link2, Pencil, Plus, RefreshCw, Trash2, TriangleAlert } from 'lucide-vue-next'
import { api, byId, canChange, config, loadConfig, nameOf } from '../api'
import { serverText, t } from '../i18n'
import { kinds, labelOf } from '../kinds'
import { linkOf, links, useLinks } from '../links'
import { loadSites, useSites } from '../sites'
import { toast, toastError } from '../toast'
import DeleteDialog from '../dialogs/DeleteDialog.vue'
import ObjectDialog from '../dialogs/ObjectDialog.vue'
import ActionsMenu from '../components/ActionsMenu.vue'
import FlowCell from '../components/FlowCell.vue'
import LinkState from '../components/LinkState.vue'
import SiteState from '../components/SiteState.vue'
import SiteFileDialog from '../dialogs/SiteFileDialog.vue'
import SiteKeyDialog from '../dialogs/SiteKeyDialog.vue'
import ToggleSwitch from '../components/ToggleSwitch.vue'
import UsesDialog from '../dialogs/UsesDialog.vue'

const props = defineProps({ kind: String })
const it = computed(() => kinds[props.kind])
if (props.kind === 'interface') useLinks()
const tunnel = ['vpn_site', 'ipsec_connection'].includes(props.kind)
if (tunnel) useSites()
const filing = ref(null)
const keying = ref(null)
const search = ref(useRoute().query.find || '') // an object that another page points at
const group = ref('')
const editing = ref(null)
const deleting = ref(null)
const using = ref(null)
const busy = ref(false)
const limit = ref(100)
watch(
  () => props.kind,
  () => (search.value = group.value = ''),
)
watch([() => props.kind, search, group], () => (limit.value = 100))

// every name that an object refers to, also through groups
function names(ids, seen = new Set()) {
  for (const id of ids) {
    if (typeof id !== 'string' || seen.has(id)) continue
    const o = byId(id)
    if (!o) continue
    seen.add(id)
    names(o.data?.members || [], seen)
  }
  return seen
}
const all = computed(() =>
  config.objects
    .filter((o) => o.kind === props.kind)
    .map((o, i) => {
      const cells = it.value.columns.map((c) => (c.show ? c.show(o.data).filter(Boolean) : []))
      const used = [...names(Object.values(o.data).flat())].map(nameOf)
      return {
        o,
        cells,
        position: i + 1,
        warnings: config.warnings.filter((w) => w.object === o.id).map((w) => serverText(w.message)),
        text: [o.id, o.name, o.comment, o.data.group, ...cells.flat(), ...used].join(' ').toLowerCase(),
      }
    }),
)
const groups = computed(() => [...new Set(all.value.map((r) => r.o.data.group).filter(Boolean))].sort((a, b) => a.localeCompare(b)))
const rows = computed(() => {
  const words = search.value.toLowerCase().split(/\s+/).filter(Boolean)
  return all.value.filter((r) => (!group.value || r.o.data.group === group.value) && words.every((w) => r.text.includes(w)))
})

async function change(done, ...request) {
  busy.value = true
  try {
    await api(...request)
    await loadConfig()
    toast(done)
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}
const toggle = (o) =>
  change(
    o.data.enabled ? t('{name} was turned off', { name: labelOf(o) }) : t('{name} was turned on', { name: labelOf(o) }),
    'PUT',
    `/objects/${o.id}`,
    { ...o, data: { ...o.data, enabled: !o.data.enabled } },
  )

const restart = (o) => change(t('The tunnel {name} starts again', { name: o.name }), 'POST', `/sites/${o.id}/restart`).then(loadSites)

const dragged = ref(null)
const over = ref(null)
function move(row, position) {
  const to = Math.min(Math.max(Math.trunc(position) || row.position, 1), all.value.length)
  if (to !== row.position)
    change(t('{name} was moved to position {n}', { name: labelOf(row.o), n: to }), 'POST', `/objects/${row.o.id}/position`, {
      position: to - 1,
    })
}
function typed(row, input) {
  move(row, Number(input.value))
  input.value = row.position // the list shows the new one when the server accepts it
}
function drop(row) {
  if (dragged.value) move(dragged.value, row.position)
  dragged.value = over.value = null
}

const clone = (o) =>
  (editing.value = { kind: o.kind, name: o.name && t('Copy of {name}', { name: o.name }), comment: o.comment, data: o.data })
const actions = (o) => [
  ...(canChange()
    ? [
        { label: t('Edit'), icon: Pencil, run: () => (editing.value = o) },
        { label: t('Clone'), icon: Copy, run: () => clone(o) },
        ...(o.kind !== 'vpn_site'
          ? []
          : [
              o.data.role === 'server'
                ? { label: t('File for the other end'), icon: FileDown, run: () => (filing.value = o) }
                : { label: t('Import the file'), icon: FileUp, run: () => (filing.value = o) },
            ]),
        ...(o.kind === 'ipsec_connection' ? [{ label: t('Set the key'), icon: KeyRound, run: () => (keying.value = o) }] : []),
        ...(tunnel && o.data.enabled ? [{ label: t('Restart the tunnel'), icon: RefreshCw, run: () => restart(o) }] : []),
      ]
    : []),
  ...(it.value.nameless ? [] : [{ label: t('Uses'), icon: Link2, run: () => (using.value = o) }]),
  ...(canChange() ? [{ label: t('Delete'), icon: Trash2, danger: true, run: () => (deleting.value = o) }] : []),
]
</script>

<template>
  <section class="section fill">
    <div class="flex items-center gap-2 border-b border-line p-2">
      <button v-if="canChange()" type="button" class="btn btn-icon" @click="editing = { kind }">
        <Plus class="tone-add size-4" />{{ t(it.create) }}…
      </button>
      <select v-if="groups.length" v-model="group" class="field" :aria-label="t('Group')">
        <option value="">{{ t('All groups') }}</option>
        <option v-for="g in groups" :key="g">{{ g }}</option>
      </select>
      <input v-model="search" type="search" class="field w-72" :placeholder="t('Find')" :aria-label="t('Find')" />
      <span class="ml-auto text-fg-muted" aria-live="polite">{{ t('{n} of {total}', { n: rows.length, total: all.length }) }}</span>
    </div>
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <th class="w-28">{{ t('Actions') }}</th>
            <th v-if="it.ordered" class="w-24">{{ t('Position') }}</th>
            <th class="w-16">{{ t('On') }}</th>
            <th v-if="!it.nameless">{{ t('Name') }}</th>
            <th v-for="c in it.columns" :key="c.label" :class="c.flow ? 'w-2/5 !text-center' : c.wide && 'w-1/5'">{{ t(c.label) }}</th>
            <th>{{ t('Comment') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="r in rows.slice(0, limit)"
            :key="r.o.id"
            :class="{ 'row-off': !r.o.data.enabled, 'row-over': over === r.o.id && dragged }"
            @dragover="dragged && ($event.preventDefault(), (over = r.o.id))"
            @drop.prevent="drop(r)"
          >
            <td><ActionsMenu :of="labelOf(r.o)" :actions="actions(r.o)" /></td>
            <td v-if="it.ordered" class="whitespace-nowrap">
              <span v-if="canChange()" class="flex items-center gap-1">
                <span
                  class="cursor-grab text-fg-muted"
                  draggable="true"
                  :title="t('Drag to move')"
                  @dragstart="((dragged = r), $event.dataTransfer.setData('text/plain', r.position))"
                  @dragend="dragged = over = null"
                  ><GripVertical class="size-4"
                /></span>
                <input
                  type="number"
                  class="field w-14"
                  min="1"
                  :max="all.length"
                  :value="r.position"
                  :disabled="busy"
                  :aria-label="t('Position of {name}', { name: labelOf(r.o) })"
                  @change="typed(r, $event.target)"
                />
              </span>
              <template v-else>{{ r.position }}</template>
            </td>
            <td>
              <ToggleSwitch
                :on="r.o.data.enabled"
                :disabled="busy || !canChange()"
                :label="r.o.data.enabled ? t('Turn off {name}', { name: labelOf(r.o) }) : t('Turn on {name}', { name: labelOf(r.o) })"
                @click="toggle(r.o)"
              />
            </td>
            <td v-if="!it.nameless" class="font-semibold">{{ r.o.name }}</td>
            <td v-for="(c, i) in it.columns" :key="c.label">
              <FlowCell v-if="c.flow" v-bind="c.flow(r.o.data)" />
              <template v-else-if="c.state"><LinkState v-if="links.known" :link="linkOf(r.o.data)" :enabled="r.o.data.enabled" /></template>
              <SiteState v-else-if="c.tunnel" :id="r.o.id" />
              <template v-else>
                <div v-for="(line, j) in r.cells[i]" :key="j">{{ line }}</div>
              </template>
            </td>
            <td class="text-fg-muted">
              <div v-if="r.o.data.group" class="font-semibold">{{ t('Group: {name}', { name: r.o.data.group }) }}</div>
              {{ r.o.comment }}
              <div v-for="w in r.warnings" :key="w" class="flex gap-1 text-warn">
                <TriangleAlert class="mt-0.5 size-4 flex-none" />{{ w }}
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="!rows.length" class="p-4 text-fg-muted">{{ all.length ? t('Nothing found.') : t('There is nothing here yet.') }}</p>
    <p v-if="rows.length > limit" class="p-2">
      <button type="button" class="linkbtn" @click="limit += 200">{{ t('Show more') }}</button>
    </p>
    <ObjectDialog v-if="editing" :object="editing" :choices="[kind]" @close="editing = null" />
    <DeleteDialog v-if="deleting" :object="deleting" @close="deleting = null" />
    <UsesDialog v-if="using" :object="using" @close="using = null" />
    <SiteKeyDialog v-if="keying" :site="keying" @close="keying = null" />
    <SiteFileDialog v-if="filing" :site="filing" @close="filing = null" />
  </section>
</template>
