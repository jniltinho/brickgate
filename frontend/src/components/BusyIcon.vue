<script setup>
// The icon of a button that saves: it turns while the server works.
import { Check, LoaderCircle } from 'lucide-vue-next'

defineProps({ busy: Boolean })
</script>

<template>
  <component :is="busy ? LoaderCircle : Check" class="size-4" :class="busy && 'motion-safe:animate-spin'" aria-hidden="true" />
</template>
