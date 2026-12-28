<script setup>
// One line about the VPN server: off, running, or why it does not run.
import { byId } from '../api'
import { t } from '../i18n'
import { vpn } from '../vpn'

const enabled = () => byId('vpn')?.data.enabled
</script>

<template>
  <p class="flex items-center gap-2 border-b border-line bg-surface-2 px-3 py-2">
    <span
      class="size-2.5 flex-none rounded-full"
      :class="!enabled() ? 'bg-fg-muted' : vpn.running ? 'bg-ok' : 'bg-err'"
      aria-hidden="true"
    />
    <b>{{ !enabled() ? t('The VPN server is off') : vpn.running ? t('The VPN server is running') : t('The VPN server is not running') }}</b>
    <span v-if="enabled() && (vpn.problem || vpn.error)" class="text-err">{{ vpn.problem || vpn.error }}</span>
    <span class="ml-auto"><slot /></span>
  </p>
</template>
