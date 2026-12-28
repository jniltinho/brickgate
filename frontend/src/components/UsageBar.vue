<script setup>
// A value with a bar as long as its part of the largest one.
defineProps({ part: Number })
</script>

<template>
  <div class="tabular-nums">
    <slot />
    <div class="mt-0.5 h-1 rounded-full bg-surface-2" aria-hidden="true">
      <div class="h-1 rounded-full bg-info" :style="{ width: `${Math.min(100, 100 * part) || 0}%` }" />
    </div>
  </div>
</template>
