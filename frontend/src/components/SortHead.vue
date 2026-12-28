<script setup>
// The title of a column, which sorts the list: up, down, and as it was.
import { computed } from 'vue'
import { ArrowDown, ArrowUp, ChevronsUpDown } from 'lucide-vue-next'

const props = defineProps({ list: Object, by: String })
const now = computed(() => ({ [props.by]: 'ascending', ['-' + props.by]: 'descending' })[props.list.state.sort] || 'none')
const next = () => (props.list.state.sort = { none: props.by, ascending: '-' + props.by, descending: '' }[now.value])
</script>

<template>
  <th :aria-sort="now">
    <button type="button" class="sort" @click="next">
      <slot /><component
        :is="{ none: ChevronsUpDown, ascending: ArrowUp, descending: ArrowDown }[now]"
        class="size-3.5"
        aria-hidden="true"
      />
    </button>
  </th>
</template>
