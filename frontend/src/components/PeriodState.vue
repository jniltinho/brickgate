<script setup>
// Whether a time period holds now. The firewall says so: the clock and the time zone of the browser do not count.
import { computed } from 'vue'
import { config } from '../api'
import { t } from '../i18n'

const props = defineProps({ id: String })
const state = computed(() => {
  const p = config.periods[props.id]
  if (!p) return null
  if (p.holds) return [t('Holds now'), 'text-ok']
  return p.changes_in ? [t('Not now'), 'text-fg-muted'] : [t('Over'), 'text-warn']
})
</script>

<template>
  <span v-if="state" class="font-semibold whitespace-nowrap" :class="state[1]">[{{ state[0] }}]</span>
</template>
