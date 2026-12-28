<script setup>
// A host by its name with the address under it, leading to its page. What the network says is only text.
import { toHost } from '../usage'

defineProps({ address: String, name: String, inter: String })
</script>

<template>
  <RouterLink :to="toHost(inter, address)" class="linkbtn max-w-80 truncate text-left" :title="name">{{ name || address }}</RouterLink>
  <div v-if="name && name !== address" class="text-fg-muted">{{ address }}</div>
</template>
