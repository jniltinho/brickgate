<script setup>
// The themes that this firewall offers, each with a small console in its colours. The first one cannot be taken away.
import { t } from '../i18n'
import { firstTheme, isOffered, themes, usual } from '../themes'
import ToggleSwitch from './ToggleSwitch.vue'

const model = defineModel()
function turn(id) {
  const now = model.value ?? usual
  model.value = now.includes(id) ? now.filter((x) => x !== id) : [...now, id]
}
</script>

<template>
  <ul class="looks">
    <li v-for="x in themes" :key="x.id" :class="{ off: !isOffered(x.id, model) }">
      <span class="swatch look" :data-theme="x.id" aria-hidden="true">
        <b />
        <s><u /><u class="on" /><u /><u /></s>
        <em><u /><u /><u /><strong /></em>
      </span>
      <span class="flex items-center gap-2 p-2">
        <span class="min-w-0 flex-1">
          <span class="block truncate font-semibold">{{ x.name }}</span>
          <span class="text-fg-muted">{{ x.id === firstTheme ? t('Default') : x.scheme === 'dark' ? t('Dark') : t('Light') }}</span>
        </span>
        <ToggleSwitch :on="isOffered(x.id, model)" :label="x.name" :disabled="x.id === firstTheme" @click="turn(x.id)" />
      </span>
    </li>
  </ul>
</template>
