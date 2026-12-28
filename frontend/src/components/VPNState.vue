<script setup>
// One line about a server of the VPN: off, running, or why it does not run.
import { byId } from '../api'
import { t } from '../i18n'

const props = defineProps({ kind: String, state: Object })
const enabled = () => byId(props.kind)?.data.enabled
</script>

<template>
  <p class="flex items-center gap-2 border-b border-line px-3 py-2">
    <span
      class="size-2.5 flex-none rounded-full"
      :class="!enabled() ? 'bg-fg-muted' : state.running ? 'bg-ok' : 'bg-err'"
      aria-hidden="true"
    />
    <b>{{
      !enabled() ? t('The VPN server is off') : state.running ? t('The VPN server is running') : t('The VPN server is not running')
    }}</b>
    <span v-if="enabled() && (state.problem || state.error)" class="text-err">{{ state.problem || state.error }}</span>
    <span class="ml-auto"><slot /></span>
  </p>
</template>
