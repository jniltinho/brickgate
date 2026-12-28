<script setup>
// Over the pages of the network usage: its state, and which interface is shown. They are never added together: a
// connection between two of them would count twice.
import { t } from '../i18n'
import { usage } from '../usage'
import UsageState from './UsageState.vue'

defineProps({ chosen: String })
defineEmits(['choose'])
</script>

<template>
  <UsageState>
    <span class="flex items-center gap-4">
      <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer" class="linkbtn">{{ t('Countries by DB-IP') }}</a>
      <label v-if="usage.interfaces.length" class="flex items-center gap-2"
        >{{ t('Interface') }}
        <select class="field" :value="chosen" @change="$emit('choose', $event.target.value)">
          <option v-for="i in usage.interfaces" :key="i.id" :value="i.id">{{ i.name }} ({{ i.device }})</option>
        </select></label
      >
    </span>
  </UsageState>
</template>
