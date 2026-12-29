<script setup>
// A tunnel between two offices, drawn as one: what is behind this end and its interface, what joins them, the other end.
import { nameOf } from '../api'
import { t } from '../i18n'
import { siteOf } from '../sites'
import ObjectIcon from './ObjectIcon.vue'

defineProps({ id: String, data: Object, how: Array })
</script>

<template>
  <div class="flow">
    <ul class="flow-from">
      <li v-for="id in data.local" :key="id">{{ nameOf(id) }}<ObjectIcon :id="id" /></li>
      <li v-if="data.interface" class="text-fg-muted">{{ nameOf(data.interface) }}<ObjectIcon :id="data.interface" /></li>
    </ul>
    <div class="text-center">
      <svg viewBox="0 0 100 14" class="w-full text-tunnel" :class="siteOf(id)?.state === 'up' && 'flow-run'" aria-hidden="true">
        <path d="M0 7l10-6v3.500h80V1l10 6-10 6V9.500H10V13z" fill="currentColor" />
      </svg>
      <div v-for="line in how.filter(Boolean)" :key="line">{{ line }}</div>
      <div class="text-fg-muted">{{ data.auto_rule ? t('Automatic firewall rule') : t('No automatic firewall rule') }}</div>
    </div>
    <ul>
      <li v-for="id in data.remote" :key="id"><ObjectIcon :id="id" />{{ nameOf(id) }}</li>
      <li v-if="data.gateway" class="text-fg-muted"><ObjectIcon :id="data.gateway" />{{ nameOf(data.gateway) }}</li>
      <li v-else-if="data.interface" class="text-fg-muted">{{ t('No fixed address') }}</li>
      <li v-if="data.remote_id" class="text-fg-muted">{{ data.remote_id }}</li>
    </ul>
  </div>
</template>
