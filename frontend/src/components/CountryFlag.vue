<script setup>
// The flag of a country by its two letters. The drawings are ours to serve: Windows has no such letters in its fonts.
import { computed } from 'vue'
import { countryName, flags, loadFlags } from '../countries'

const props = defineProps({ code: String })
loadFlags()
const name = computed(() => countryName(props.code))
const picture = computed(() => flags.value?.[props.code])
</script>

<template>
  <img
    v-if="picture"
    :src="`data:image/svg+xml,${encodeURIComponent(picture)}`"
    :alt="name"
    :title="name"
    width="18"
    height="12"
    class="inline-block shrink-0 outline outline-line"
  />
  <span v-else :title="name" class="text-fg-muted">{{ code }}</span>
</template>
