<script setup>
// The list of one kind: interfaces, routes, firewall rules, translations. Kinds with an order are moved by dragging
// their handle or by typing the position.
import { computed, ref } from 'vue'
import { Copy, FileDown, FileUp, GripVertical, KeyRound, Pencil, Plus, RefreshCw, ScrollText, Trash2, TriangleAlert } from 'lucide-vue-next'
import { api, byId, canChange, config, download, loadConfig, nameOf } from '../api'
import { serverText, t } from '../i18n'
import { drawn } from '../icons'
import { kinds, labelOf } from '../kinds'
import { linkOf, links, useLinks } from '../links'
import { useList } from '../list'
import { useObjects } from '../objects'
import { loadSites, siteOf, useSites } from '../sites'
import { toast, toastError } from '../toast'
import DeleteDialog from '../dialogs/DeleteDialog.vue'
import DeleteManyDialog from '../dialogs/DeleteManyDialog.vue'
import ObjectDialog from '../dialogs/ObjectDialog.vue'
import ChooseAll from '../components/ChooseAll.vue'
import FlowCell from '../components/FlowCell.vue'
import ObjectIcon from '../components/ObjectIcon.vue'
import PeriodState from '../components/PeriodState.vue'
import LinkState from '../components/LinkState.vue'
import ListTools from '../components/ListTools.vue'
import ObjectDetails from '../components/ObjectDetails.vue'
import RowStart from '../components/RowStart.vue'
import SiteState from '../components/SiteState.vue'
import SortHead from '../components/SortHead.vue'
import SiteFileDialog from '../dialogs/SiteFileDialog.vue'
import SiteKeyDialog from '../dialogs/SiteKeyDialog.vue'
import TunnelCell from '../components/TunnelCell.vue'
import ToggleSwitch from '../components/ToggleSwitch.vue'

const props = defineProps({ kind: String })
const it = computed(() => kinds[props.kind])
if (props.kind === 'interface') useLinks()
const tunnel = ['vpn_site', 'ipsec_connection', 'wireguard_site'].includes(props.kind)
if (tunnel) useSites()
const filing = ref(null)
const keying = ref(null)
const deleting = ref(null)
const busy = ref(false)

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
        id: o.id,
        o,
        cells,
        types: [o.data.group],
        sort: {
          name: o.name,
          comment: o.comment,
          on: Number(o.data.enabled),
          ...Object.fromEntries(it.value.columns.map((c, j) => [c.label, cells[j].join(' ')])),
        },
        position: i + 1,
        warnings: config.warnings.filter((w) => w.object === o.id).map((w) => serverText(w.message)),
        text: [o.id, o.name, o.comment, o.data.group, ...cells.flat(), ...used].join(' ').toLowerCase(),
      }
    }),
)
const groups = computed(() => [...new Set(all.value.map((r) => r.o.data.group).filter(Boolean))].sort((a, b) => a.localeCompare(b)))
const list = useList(all, { ordered: kinds[props.kind].ordered })
const { editing, edit, detailed, details, many, erasing, erase } = useObjects(list, { switches: true })
const width = computed(() => 3 + it.value.columns.length + !!many.value + !!it.value.ordered + !it.value.nameless)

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
async function toggle(o) {
  const mine = editing.value?.id === o.id && editing.value.version === o.version
  await change(
    o.data.enabled ? t('{name} was turned off', { name: labelOf(o) }) : t('{name} was turned on', { name: labelOf(o) }),
    'PUT',
    `/objects/${o.id}`,
    { ...o, data: { ...o.data, enabled: !o.data.enabled } },
  )
  if (mine) editing.value = byId(o.id) // the open form is of the version that this made
}

const restart = (o) => change(t('The tunnel {name} starts again', { name: o.name }), 'POST', `/sites/${o.id}/restart`).then(loadSites)

// a new connection with a key is of no use without it: it is asked for right away
const fresh = ref(null)
const keyless = (id) => (fresh.value = !editing.value.id && props.kind === 'ipsec_connection' ? id : null)
function closed() {
  const o = byId(fresh.value)
  editing.value = fresh.value = null
  if (o && o.data.auth !== 'certificate') keying.value = o
}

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

const clone = (o) => edit({ kind: o.kind, name: o.name && t('Copy of {name}', { name: o.name }), comment: o.comment, data: o.data })
const actions = (o) => [
  ...(canChange()
    ? [
        { label: t('Edit'), icon: Pencil, run: () => edit(o) },
        { label: t('Clone'), icon: Copy, run: () => clone(o) },
        ...(o.kind !== 'vpn_site'
          ? []
          : [
              o.data.role === 'server'
                ? { label: t('File for the other end'), icon: FileDown, run: () => (filing.value = o) }
                : { label: t('Import the file'), icon: FileUp, run: () => (filing.value = o) },
            ]),
        ...(o.kind === 'ipsec_connection' && o.data.auth !== 'certificate'
          ? [{ label: t('Set the key'), icon: KeyRound, run: () => (keying.value = o) }]
          : []),
        ...(tunnel && o.data.enabled ? [{ label: t('Restart the tunnel'), icon: RefreshCw, run: () => restart(o) }] : []),
      ]
    : []),
  ...(siteOf(o.id)?.certificate
    ? [
        {
          label: t('Certificate of this end'),
          icon: FileDown,
          run: () => download(new Blob([siteOf(o.id).certificate], { type: 'application/x-pem-file' }), `${o.name}.crt`),
        },
      ]
    : []),
  ...(canChange() ? [{ label: t('Delete'), icon: Trash2, danger: true, run: () => (deleting.value = o) }] : []),
]
</script>

<template>
  <section class="section fill">
    <p v-if="it.about" class="border-b border-line px-3 py-2 text-fg-muted">{{ t(it.about) }}</p>
    <ListTools :list="list" :actions="many">
      <button v-if="canChange()" type="button" class="btn btn-icon" @click="edit({ kind })">
        <Plus class="tone-add size-4" />{{ t(it.create) }}…
      </button>
      <RouterLink v-if="kind === 'rule'" to="/logs/firewall/live" class="btn btn-icon">
        <ScrollText class="size-4" aria-hidden="true" />{{ t('Open live log') }}
      </RouterLink>
      <select v-if="groups.length" v-model="list.state.type" class="field" :aria-label="t('Group')">
        <option value="">{{ t('All groups') }}</option>
        <option v-for="g in groups" :key="g">{{ g }}</option>
      </select>
    </ListTools>
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <ChooseAll v-if="many" :list="list" />
            <th class="w-36">{{ t('Actions') }}</th>
            <th v-if="it.ordered" class="w-24">{{ t('Position') }}</th>
            <th class="w-16">{{ t('On') }}</th>
            <SortHead v-if="!it.nameless" :list="list" by="name">{{ t('Name') }}</SortHead>
            <template v-for="c in it.columns" :key="c.label">
              <SortHead v-if="c.show && !it.ordered" :list="list" :by="c.label" :class="c.wide && 'w-1/5'">{{ t(c.label) }}</SortHead>
              <th v-else :class="c.flow || c.ends ? 'w-1/2 !text-center' : c.wide && 'w-1/5'">{{ t(c.label) }}</th>
            </template>
            <th>{{ t('Comment') }}</th>
          </tr>
        </thead>
        <tbody>
          <template v-for="r in list.shown.value" :key="r.id">
            <tr
              :class="{ 'row-off': !r.o.data.enabled, 'row-chosen': list.chosen.has(r.id), 'row-over': over === r.o.id && dragged }"
              @dragover="dragged && ($event.preventDefault(), (over = r.o.id))"
              @drop.prevent="drop(r)"
            >
              <RowStart
                :id="r.id"
                :list="list"
                :name="labelOf(r.o)"
                :actions="actions(r.o)"
                :choosable="!!many"
                :open="detailed === r.id"
                @details="details(r.id)"
              />
              <td v-if="it.ordered" class="whitespace-nowrap">
                <span v-if="canChange()" class="flex items-center gap-0.5">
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
                    class="field position"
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
              <td v-if="!it.nameless" class="font-semibold">
                <span class="flex items-center gap-1.5"><ObjectIcon v-if="drawn(kind)" :id="r.o.id" />{{ r.o.name }}</span>
              </td>
              <td v-for="(c, i) in it.columns" :key="c.label">
                <FlowCell v-if="c.flow" v-bind="c.flow(r.o.data)" />
                <template v-else-if="c.state"
                  ><LinkState v-if="links.known" :link="linkOf(r.o.data)" :enabled="r.o.data.enabled"
                /></template>
                <SiteState v-else-if="c.tunnel" :id="r.o.id" />
                <TunnelCell v-else-if="c.ends" :id="r.o.id" :data="r.o.data" :how="c.ends(r.o.data)" />
                <template v-else>
                  <div v-for="(line, j) in r.cells[i]" :key="j">{{ line }}</div>
                </template>
              </td>
              <td class="text-fg-muted">
                <div v-if="r.o.data.group" class="font-semibold">{{ t('Group: {name}', { name: r.o.data.group }) }}</div>
                <div v-if="r.o.data.period" class="flex flex-wrap items-center gap-1.5">
                  <ObjectIcon :id="r.o.data.period" />{{ nameOf(r.o.data.period) }}<PeriodState :id="r.o.data.period" />
                </div>
                <div v-if="r.o.data.limit">{{ t('At most {n} new connections per minute from each source', { n: r.o.data.limit }) }}</div>
                {{ r.o.comment }}
                <div v-for="w in r.warnings" :key="w" class="flex gap-1 text-warn">
                  <TriangleAlert class="mt-0.5 size-4 flex-none" />{{ w }}
                </div>
              </td>
            </tr>
            <tr v-if="detailed === r.id" class="row-details">
              <td :colspan="width"><ObjectDetails :object="r.o" /></td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <p v-if="!list.found.value.length" class="p-3 text-fg-muted">
      {{ all.length ? t('Nothing found.') : t('There is nothing here yet.') }}
    </p>
    <ObjectDialog v-if="editing" :object="editing" :choices="[kind]" @saved="keyless" @close="closed" />
    <DeleteDialog v-if="deleting" :object="deleting" @close="deleting = null" />
    <DeleteManyDialog v-if="erasing" :objects="erasing" :action="erase" @close="erasing = null" />
    <SiteKeyDialog v-if="keying" :site="keying" @close="keying = null" />
    <SiteFileDialog v-if="filing" :site="filing" @close="filing = null" />
  </section>
</template>
