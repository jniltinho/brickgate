<script setup>
// A host by its name with the address under it, leading to its page. What the network says is only text.
import { toHost } from '../usage'
import CountryFlag from './CountryFlag.vue'

defineProps({ address: String, name: String, inter: String, country: String })
</script>

<template>
  <div class="flex items-center gap-1.5">
    <CountryFlag v-if="country" :code="country" />
    <RouterLink :to="toHost(inter, address)" class="linkbtn max-w-80 truncate text-left" :title="name">{{ name || address }}</RouterLink>
  </div>
  <div v-if="name && name !== address" class="text-fg-muted">{{ address }}</div>
</template>
