<script setup>
// Chooses the lines of this page, or none.
import { computed } from 'vue'
import { t } from '../i18n'

const props = defineProps({ list: Object })
const ids = computed(() => props.list.shown.value.filter((r) => !r.fixed).map((r) => r.id))
const n = computed(() => ids.value.filter((id) => props.list.chosen.has(id)).length)
const toggle = (on) => (on ? ids.value.forEach((id) => props.list.chosen.add(id)) : props.list.chosen.clear())
</script>

<template>
  <th class="w-8 !pr-0">
    <input
      type="checkbox"
      class="size-4 align-middle"
      :checked="n > 0 && n === ids.length"
      :indeterminate="n > 0 && n < ids.length"
      :disabled="!ids.length"
      :aria-label="t('Choose all of this page')"
      @change="toggle($event.target.checked)"
    />
  </th>
</template>
