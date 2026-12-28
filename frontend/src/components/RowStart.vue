<script setup>
// The first cells of a line: to choose it, what can be done with it, and its details.
import { Info } from 'lucide-vue-next'
import { t } from '../i18n'
import ActionsMenu from './ActionsMenu.vue'

defineProps({ list: Object, id: String, name: String, actions: Array, choosable: Boolean, fixed: Boolean, open: Boolean })
defineEmits(['details'])
</script>

<template>
  <td v-if="choosable" class="!pr-0">
    <input
      v-if="!fixed"
      type="checkbox"
      class="mt-0.5 size-4"
      :checked="list.chosen.has(id)"
      :aria-label="t('Choose {name}', { name })"
      @change="$event.target.checked ? list.chosen.add(id) : list.chosen.delete(id)"
    />
  </td>
  <td>
    <span class="flex items-center gap-1">
      <ActionsMenu :of="name" :actions="actions" />
      <button
        type="button"
        class="info-btn"
        :aria-expanded="open"
        :title="t('Details')"
        :aria-label="t('Details of {name}', { name })"
        @click="$emit('details')"
      >
        <Info class="size-4" />
      </button>
    </span>
  </td>
</template>
