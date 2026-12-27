<script setup>
// References to other objects: type to search, Enter to add. The browser's own list does the filtering.
import { computed, ref, useId } from 'vue'
import { X } from 'lucide-vue-next'
import { config, nameOf } from '../api'
import { t } from '../i18n'
import { classes } from '../kinds'

const props = defineProps({ field: Object, self: String, inputId: String, invalid: Boolean })
const model = defineModel()
const many = computed(() => props.field.type === 'refs')
const chosen = computed(() => (many.value ? model.value || [] : model.value ? [model.value] : []))
const options = computed(() =>
  [
    ...config.objects.filter((o) => classes[props.field.of].includes(o.kind)),
    ...(props.field.of === 'network' ? config.automatic : []),
    ...(props.field.of === 'service' ? config.predefined : []),
  ].filter((o) => o.id !== props.self && !chosen.value.includes(o.id)),
)
const text = ref('')
const unknown = ref(false)
const list = useId()

function add(final) {
  const wanted = text.value.trim().toLowerCase()
  const o = wanted && options.value.find((x) => x.name.toLowerCase() === wanted)
  unknown.value = final && !!wanted && !o
  if (!o) return
  model.value = many.value ? [...chosen.value, o.id] : o.id
  text.value = ''
}
function remove(id) {
  model.value = many.value ? chosen.value.filter((x) => x !== id) : ''
}
</script>

<template>
  <div>
    <ul v-if="chosen.length" class="mb-1 flex flex-wrap gap-1">
      <li v-for="id in chosen" :key="id" class="flex items-center gap-1 border border-line bg-surface-2 px-2 py-0.5">
        {{ nameOf(id) }}
        <button type="button" :aria-label="t('Remove {name}', { name: nameOf(id) })" @click="remove(id)"><X class="size-3.5" /></button>
      </li>
    </ul>
    <template v-if="many || !chosen.length">
      <input
        :id="inputId"
        v-model="text"
        class="field w-full"
        :list="list"
        :placeholder="t('Search by name')"
        :aria-invalid="invalid || unknown"
        @input="add(false)"
        @change="add(true)"
        @keydown.enter.prevent="add(true)"
      />
      <datalist :id="list"><option v-for="o in options" :key="o.id" :value="o.name" /></datalist>
      <p v-if="unknown" class="text-err">{{ t('There is no object with this name') }}</p>
    </template>
  </div>
</template>
