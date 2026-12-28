<script setup>
// The wall behind the pages without a session; it turns to the error colour when somebody is refused.
defineProps({ refused: Boolean })
</script>

<template>
  <div class="wall" :class="{ refused }" aria-hidden="true" />
</template>

<style scoped>
.wall {
  position: absolute;
  inset: 0;
  overflow: hidden;
  /* the colour of the light: never dark, as the action colour of a light theme is, or it would cast a shadow */
  color: oklch(from var(--color-action) max(l, 0.78) c h);
  background: color-mix(in srgb, currentColor 13%, transparent);
  mask:
    url('/wall.svg') center / 8.25rem 5.5rem,
    radial-gradient(50% 65% at 50% 35%, #000 25%, transparent);
  mask-composite: intersect;
  transition: color 0.4s;
}
/* a light that drifts along the wall; only its transform moves, so nothing is laid out again */
.wall::before {
  content: '';
  position: absolute;
  inset: 0 25%;
  background: radial-gradient(closest-side, color-mix(in srgb, currentColor 32%, transparent), transparent);
  animation: drift 16s ease-in-out infinite alternate;
}
.wall.refused {
  color: oklch(from var(--color-err) max(l, 0.65) c h);
}
@keyframes drift {
  from {
    transform: translate(-60%, -20%);
  }
  to {
    transform: translate(60%, 10%);
  }
}
@media (prefers-reduced-motion: reduce) {
  .wall {
    transition: none;
  }
  .wall::before {
    animation: none;
  }
}
</style>
