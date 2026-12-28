<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Copy, Link2, Pencil, Plus, Trash2, TriangleAlert } from 'lucide-vue-next'
import { canChange, config } from '../api'
import { serverText, t } from '../i18n'
import { classes, kinds } from '../kinds'
import DeleteDialog from '../dialogs/DeleteDialog.vue'
import ObjectDialog from '../dialogs/ObjectDialog.vue'
import ActionsMenu from '../components/ActionsMenu.vue'
import ObjectIcon from '../components/ObjectIcon.vue'
import UsesDialog from '../dialogs/UsesDialog.vue'

const props = defineProps({ of: String })
const route = useRoute()
const kind = ref(route.query.type || '')
const search = ref('')
const editing = ref(null)
const deleting = ref(null)
const using = ref(null)
const limit = ref(100)
watch(
  () => [props.of, route.query.type],
  () => ((kind.value = route.query.type || ''), (search.value = ''), (limit.value = 100)),
)

const all = computed(() =>
  [
    ...config.objects.filter((o) => classes[props.of].includes(o.kind)),
    ...(props.of === 'service' ? config.predefined : config.automatic).map((o) => ({ ...o, fixed: true })),
  ]
    .map((o) => ({
      ...o,
      summary: o.data ? kinds[o.kind].summary(o.data).filter(Boolean).join(', ') : '',
      warnings: config.warnings.filter((w) => w.object === o.id).map((w) => serverText(w.message)),
    }))
    .sort((a, b) => a.name.localeCompare(b.name)),
)
const rows = computed(() => {
  const words = search.value.toLowerCase().split(/\s+/).filter(Boolean)
  return all.value.filter((o) => {
    if (kind.value === 'fixed' ? !o.fixed : kind.value && o.kind !== kind.value) return false
    const text = `${o.name} ${o.summary} ${o.comment || ''}`.toLowerCase()
    return words.every((w) => text.includes(w))
  })
})
watch([kind, search], () => (limit.value = 100))

const create = () => (editing.value = { kind: kinds[kind.value] ? kind.value : classes[props.of][0] })
const clone = (o) => (editing.value = { kind: o.kind, name: t('Copy of {name}', { name: o.name }), comment: o.comment, data: o.data })
const actions = (o) => [
  ...(canChange() && !o.fixed ? [{ label: t('Edit'), icon: Pencil, run: () => (editing.value = o) }] : []),
  ...(canChange() && o.data && o.data.protocol !== 'any' ? [{ label: t('Clone'), icon: Copy, run: () => clone(o) }] : []),
  { label: t('Uses'), icon: Link2, run: () => (using.value = o) },
  ...(canChange() && !o.fixed ? [{ label: t('Delete'), icon: Trash2, danger: true, run: () => (deleting.value = o) }] : []),
]
</script>

<template>
  <section class="section fill">
    <div class="flex items-center gap-2 border-b border-line p-2">
      <button v-if="canChange()" type="button" class="btn btn-icon" @click="create">
        <Plus class="tone-add size-4" />
        {{ of === 'service' ? t('New service definition…') : t('New network definition…') }}
      </button>
      <select v-model="kind" class="field" :aria-label="t('Type')">
        <option value="">{{ t('All types') }}</option>
        <option v-for="k in classes[of]" :key="k" :value="k">{{ t(kinds[k].label) }}</option>
        <option value="fixed">{{ of === 'service' ? t('Predefined') : t('Automatic') }}</option>
      </select>
      <input v-model="search" type="search" class="field w-72" :placeholder="t('Find')" :aria-label="t('Find')" />
      <span class="ml-auto text-fg-muted" aria-live="polite">{{ t('{n} of {total}', { n: rows.length, total: all.length }) }}</span>
    </div>
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <th class="w-28">{{ t('Actions') }}</th>
            <th class="w-1/4">{{ t('Name') }}</th>
            <th class="w-40">{{ t('Type') }}</th>
            <th>{{ t('Content') }}</th>
            <th class="w-1/4">{{ t('Comment') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="o in rows.slice(0, limit)" :key="o.id">
            <td><ActionsMenu :of="o.name" :actions="actions(o)" /></td>
            <td class="font-semibold">
              <span class="flex items-center gap-1.5"><ObjectIcon :id="o.id" />{{ o.name }}</span>
            </td>
            <td>{{ o.kind ? t(kinds[o.kind].label) : t('Automatic') }}</td>
            <td>{{ o.summary }}</td>
            <td class="text-fg-muted">
              {{ o.comment }}
              <div v-for="w in o.warnings" :key="w" class="flex gap-1 text-warn">
                <TriangleAlert class="mt-0.5 size-4 flex-none" />{{ w }}
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="!rows.length" class="p-4 text-fg-muted">{{ t('Nothing found.') }}</p>
    <p v-if="rows.length > limit" class="p-2">
      <button type="button" class="linkbtn" @click="limit += 200">{{ t('Show more') }}</button>
    </p>
    <ObjectDialog v-if="editing" :object="editing" :choices="classes[of]" @close="editing = null" />
    <DeleteDialog v-if="deleting" :object="deleting" @close="deleting = null" />
    <UsesDialog v-if="using" :object="using" @close="using = null" />
  </section>
</template>
