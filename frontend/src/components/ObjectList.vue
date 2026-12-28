<script setup>
// The list beside a form, as in UTM: an object is dragged from it to a field, or clicked to go to the current one.
import { computed, ref, watch } from 'vue'
import { Plus, X } from 'lucide-vue-next'
import { t } from '../i18n'
import { classes, kinds } from '../kinds'
import { candidates, dragged } from '../assets'
import ObjectIcon from './ObjectIcon.vue'

const props = defineProps({ field: Object, self: String, form: Object })
const emit = defineEmits(['pick', 'close'])
const search = ref('')
const kind = ref('')
watch(
  () => props.field.of,
  () => (search.value = kind.value = ''),
)
const found = computed(() => {
  const words = search.value.toLowerCase().split(/\s+/).filter(Boolean)
  return candidates(props.field, props.self, props.form)
    .map((o) => ({ ...o, content: o.data && kinds[o.kind].summary ? kinds[o.kind].summary(o.data).filter(Boolean).join(', ') : '' }))
    .filter((o) => !kind.value || (kind.value === 'automatic' ? !o.kind : o.kind === kind.value))
    .filter((o) => words.every((w) => `${o.name} ${o.content}`.toLowerCase().includes(w)))
    .sort((a, b) => a.name.localeCompare(b.name))
})
function start(e, o) {
  dragged.value = o.id
  e.dataTransfer.effectAllowed = 'copy'
  e.dataTransfer.setData('text/plain', o.name)
}
</script>

<template>
  <aside class="flex min-h-0 flex-col" :aria-label="t('Objects')">
    <div class="space-y-1.5 border-b border-line px-3 py-2">
      <div class="flex items-center justify-between">
        <b>{{
          {
            network: t('Networks'),
            service: t('Services'),
            interface: t('Interfaces'),
            time: t('Time periods'),
            dhcp: t('DHCP servers'),
            account: t('Users'),
          }[field.of]
        }}</b>
        <button type="button" :aria-label="t('Close')" :title="t('Close')" @click="emit('close')"><X class="size-4" /></button>
      </div>
      <select v-if="classes[field.of].length > 1" v-model="kind" class="field w-full" :aria-label="t('Type')">
        <option value="">{{ t('All types') }}</option>
        <option v-for="k in classes[field.of]" :key="k" :value="k">{{ t(kinds[k].label) }}</option>
        <option v-if="field.of === 'network'" value="automatic">{{ t('Automatic') }}</option>
      </select>
      <input v-model="search" type="search" class="field w-full" :placeholder="t('Find')" :aria-label="t('Find')" @keydown.enter.prevent />
    </div>
    <ul class="min-h-0 flex-1 overflow-auto px-1 py-1">
      <!-- shortcut: draws the first 200, the search reaches the others; draw on scroll if that is not enough -->
      <li v-for="o in found.slice(0, 200)" :key="o.id">
        <button
          type="button"
          class="asset"
          draggable="true"
          :title="[o.name, o.content].filter(Boolean).join(' — ')"
          @click="emit('pick', o.id)"
          @dragstart="start($event, o)"
          @dragend="dragged = null"
        >
          <ObjectIcon :id="o.id" /><span class="min-w-0 flex-1 truncate">{{ o.name }}</span>
          <Plus class="asset-add size-4" aria-hidden="true" />
        </button>
      </li>
      <li v-if="!found.length" class="p-2 text-fg-muted">{{ t('Nothing found.') }}</li>
    </ul>
    <p class="border-t border-line px-3 py-1.5 text-fg-muted">
      {{ t('Drag to a field, or click to add to {field}', { field: t(field.label) }) }}
    </p>
  </aside>
</template>
