<script setup>
// [Up], as UTM writes it: whether a device is there, on and connected.
import { computed } from 'vue'
import { t } from '../i18n'

const props = defineProps({ link: Object, enabled: { type: Boolean, default: true } })
const state = computed(() => {
  if (!props.enabled) return [t('Off'), 'text-fg-muted']
  if (!props.link) return [t('Not in this machine'), 'text-err']
  if (!props.link.up) return [t('Off'), 'text-fg-muted']
  return props.link.carrier ? [t('Up'), 'text-ok'] : [t('Disconnected'), 'text-err']
})
</script>

<template>
  <span class="font-semibold whitespace-nowrap" :class="state[1]">[{{ state[0] }}]</span>
</template>
