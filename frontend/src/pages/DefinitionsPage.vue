<script setup>
import { computed, ref } from 'vue'
import { Copy, Download, Pencil, Plus, Trash2, TriangleAlert } from 'lucide-vue-next'
import { canChange, config } from '../api'
import { serverText, t } from '../i18n'
import { classes, kinds } from '../kinds'
import { useList } from '../list'
import { fetchNow, useLists } from '../lists'
import { useObjects } from '../objects'
import DeleteDialog from '../dialogs/DeleteDialog.vue'
import DeleteManyDialog from '../dialogs/DeleteManyDialog.vue'
import ObjectDialog from '../dialogs/ObjectDialog.vue'
import ChooseAll from '../components/ChooseAll.vue'
import ListState from '../components/ListState.vue'
import ListTools from '../components/ListTools.vue'
import ObjectDetails from '../components/ObjectDetails.vue'
import ObjectIcon from '../components/ObjectIcon.vue'
import PeriodState from '../components/PeriodState.vue'
import RowStart from '../components/RowStart.vue'
import SortHead from '../components/SortHead.vue'

const props = defineProps({ of: String })
const deleting = ref(null)
if (props.of === 'network') useLists()
const periodTypes = Object.fromEntries(kinds.time_period.fields[0].options)
const fixed = computed(() => ({ network: config.automatic, service: config.predefined })[props.of] || [])
const rows = computed(() =>
  [...config.objects.filter((o) => classes[props.of].includes(o.kind)), ...fixed.value.map((o) => ({ ...o, fixed: true }))]
    .map((o) => {
      const summary = o.data ? kinds[o.kind].summary(o.data).filter(Boolean).join(', ') : ''
      const type = o.kind ? t(o.kind === 'time_period' ? periodTypes[o.data.type] : kinds[o.kind].label) : t('Automatic')
      return {
        id: o.id,
        o,
        fixed: o.fixed,
        summary,
        type,
        types: [o.kind, o.fixed && 'fixed'],
        warnings: config.warnings.filter((w) => w.object === o.id).map((w) => serverText(w.message)),
        text: `${o.id} ${o.name} ${summary} ${o.comment || ''}`.toLowerCase(),
        sort: { name: o.name, type, content: summary, comment: o.comment },
      }
    })
    .sort((a, b) => a.o.name.localeCompare(b.o.name)),
)
const list = useList(rows)
const { editing, edit, detailed, details, many, erasing, erase } = useObjects(list)

const create = () => edit({ kind: kinds[list.state.type] ? list.state.type : classes[props.of][0] })
const clone = (o) => edit({ kind: o.kind, name: t('Copy of {name}', { name: o.name }), comment: o.comment, data: o.data })
const actions = (o) => [
  ...(canChange() && !o.fixed ? [{ label: t('Edit'), icon: Pencil, run: () => edit(o) }] : []),
  ...(canChange() && o.data && o.data.protocol !== 'any' ? [{ label: t('Clone'), icon: Copy, run: () => clone(o) }] : []),
  ...(canChange() && (o.data?.url || o.data?.country) ? [{ label: t('Fetch now'), icon: Download, run: () => fetchNow(o) }] : []),
  ...(canChange() && !o.fixed ? [{ label: t('Delete'), icon: Trash2, danger: true, run: () => (deleting.value = o) }] : []),
]
</script>

<template>
  <section class="section fill">
    <ListTools :list="list" :actions="many">
      <button v-if="canChange()" type="button" class="btn btn-icon" @click="create">
        <Plus class="tone-add size-4" />
        {{ { network: t('New network definition…'), service: t('New service definition…'), time: t('New time period…') }[of] }}
      </button>
      <select v-if="of !== 'time'" v-model="list.state.type" class="field" :aria-label="t('Type')">
        <option value="">{{ t('All types') }}</option>
        <option v-for="k in classes[of]" :key="k" :value="k">{{ t(kinds[k].label) }}</option>
        <option value="fixed">{{ of === 'service' ? t('Predefined') : t('Automatic') }}</option>
      </select>
    </ListTools>
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <ChooseAll v-if="many" :list="list" />
            <th class="w-36">{{ t('Actions') }}</th>
            <SortHead :list="list" by="name" class="w-1/4">{{ t('Name') }}</SortHead>
            <SortHead :list="list" by="type" class="w-40">{{ t('Type') }}</SortHead>
            <SortHead :list="list" by="content">{{ t('Content') }}</SortHead>
            <SortHead :list="list" by="comment" class="w-1/4">{{ t('Comment') }}</SortHead>
          </tr>
        </thead>
        <tbody>
          <template v-for="{ o, id, summary, type, warnings } in list.shown.value" :key="id">
            <tr :class="{ 'row-chosen': list.chosen.has(id) }">
              <RowStart
                :id="id"
                :list="list"
                :name="o.name"
                :actions="actions(o)"
                :choosable="!!many"
                :fixed="o.fixed"
                :open="detailed === id"
                @details="details(id)"
              />
              <td class="font-semibold">
                <span class="flex items-center gap-1.5"><ObjectIcon :id="id" />{{ o.name }}</span>
              </td>
              <td>{{ type }}</td>
              <td>
                {{ summary }} <PeriodState v-if="of === 'time'" :id="id" /><ListState v-else-if="o.data?.url || o.data?.country" :id="id" />
              </td>
              <td class="text-fg-muted">
                {{ o.comment }}
                <div v-for="w in warnings" :key="w" class="flex gap-1 text-warn">
                  <TriangleAlert class="mt-0.5 size-4 flex-none" />{{ w }}
                </div>
              </td>
            </tr>
            <tr v-if="detailed === id" class="row-details">
              <td :colspan="many ? 6 : 5"><ObjectDetails :object="o" /></td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <p v-if="!list.found.value.length" class="p-3 text-fg-muted">{{ t('Nothing found.') }}</p>
    <ObjectDialog v-if="editing" :object="editing" :choices="classes[of]" @close="editing = null" />
    <DeleteDialog v-if="deleting" :object="deleting" @close="deleting = null" />
    <DeleteManyDialog v-if="erasing" :objects="erasing" :action="erase" @close="erasing = null" />
  </section>
</template>
