<script setup>
// One country, by its name in the language of the console; the value has its two letters.
import { computed } from 'vue'
import { hasFlag } from 'country-flag-icons'
import { countryName } from '../countries'
import { t } from '../i18n'

defineProps({ inputId: String, invalid: Boolean })
const model = defineModel()
const letters = [...'ABCDEFGHIJKLMNOPQRSTUVWXYZ']
const codes = letters.flatMap((a) => letters.map((b) => a + b)).filter(hasFlag)
const list = computed(() => codes.map((c) => [c.toLowerCase(), countryName(c)]).sort((a, b) => a[1].localeCompare(b[1])))
</script>

<template>
  <select :id="inputId" v-model="model" class="field w-full" :aria-invalid="invalid">
    <option :value="undefined">{{ t('No country') }}</option>
    <option v-for="[code, name] in list" :key="code" :value="code">{{ name }}</option>
  </select>
</template>
