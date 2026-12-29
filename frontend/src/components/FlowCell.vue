<script setup>
// From whom, with what, to whom: the way UTM draws a rule. The arrow tells the action, the service is under it.
import { nameOf } from '../api'
import { t } from '../i18n'
import ObjectIcon from './ObjectIcon.vue'

defineProps({ from: Array, via: Array, to: Array, action: { type: String, default: 'allow' } })
</script>

<template>
  <div class="flow">
    <ul class="flow-from">
      <li v-for="id in from" :key="id">{{ nameOf(id) }}<ObjectIcon :id="id" /></li>
    </ul>
    <div>
      <svg
        :class="action === 'allow' ? 'text-allow' : 'text-deny'"
        viewBox="0 0 100 14"
        class="flow-run w-full"
        role="img"
        :aria-label="action === 'allow' ? t('Allow') : action === 'drop' ? t('Drop') : t('Reject')"
      >
        <path v-if="action === 'allow'" d="M0 5.5h90V2l10 5-10 5V8.5H0z" fill="currentColor" />
        <path v-else d="M0 2h95v5h4l-5.5 7L88 7h4V5H0z" fill="currentColor" />
      </svg>
      <ul>
        <li v-for="id in via" :key="id"><ObjectIcon :id="id" />{{ nameOf(id) }}</li>
      </ul>
    </div>
    <ul>
      <li v-for="id in to" :key="id"><ObjectIcon :id="id" />{{ nameOf(id) }}</li>
    </ul>
  </div>
</template>
