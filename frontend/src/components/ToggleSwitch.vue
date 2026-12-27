<script setup>
defineProps({ on: Boolean, label: String })
</script>

<template>
  <button type="button" role="switch" class="switch" :aria-checked="on" :aria-label="label" :title="label"><i /></button>
</template>
