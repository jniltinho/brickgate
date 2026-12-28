<script setup>
// The network as it is being answered: what is outside, the firewall and the computers inside. The review says the same
// in words, so a screen reader skips it.
import { BrickWallFire, Globe, Monitor } from 'lucide-vue-next'
import { t } from '../i18n'

defineProps({
  host: String,
  outside: Object, // card and address, or null
  inside: Object, // card, address and pool
  open: String, // web, all or none: what passes
  busy: Boolean, // being applied
  done: Boolean,
})
</script>

<template>
  <svg viewBox="0 0 320 500" class="drawing" :class="{ busy, done }" aria-hidden="true">
    <path class="cable" :class="outside ? 'known' : 'unknown'" d="M160 96V196" />
    <path class="cable known" d="M160 296V396" />
    <!-- what goes from inside to outside -->
    <path v-if="outside && open !== 'none'" class="flow" d="M160 396V96" />

    <g class="node" :class="{ off: !outside }">
      <circle cx="160" cy="54" r="42" />
      <Globe :x="138" :y="32" :size="44" :stroke-width="1.5" />
    </g>
    <text x="214" y="58" class="name">{{ t('Internet') }}</text>

    <g class="node wallnode">
      <rect x="70" y="196" width="180" height="100" rx="6" />
      <BrickWallFire :x="142" :y="208" :size="36" :stroke-width="1.5" />
    </g>
    <text x="160" y="272" text-anchor="middle" class="name">{{ host || 'go-astaro' }}</text>

    <template v-if="outside">
      <rect class="port" x="152" y="188" width="16" height="16" rx="2" />
      <text x="178" y="140" class="name">{{ outside.card }}</text>
      <text x="178" y="158">{{ outside.address }}</text>
    </template>
    <rect class="port" x="152" y="288" width="16" height="16" rx="2" />
    <text x="178" y="340" class="name">{{ inside.card }}</text>
    <text x="178" y="358">{{ inside.address }}</text>

    <g class="node">
      <circle cx="160" cy="438" r="42" />
      <Monitor :x="140" :y="418" :size="40" :stroke-width="1.5" />
    </g>
    <text x="214" y="434" class="name">{{ t('Computers') }}</text>
    <text v-if="inside.pool" x="214" y="452">DHCP</text>
  </svg>
</template>

<style scoped>
.drawing {
  width: 100%;
  overflow: visible;
  color: var(--color-fg);
}
text {
  fill: var(--color-fg-muted);
  font-size: 14px;
}
.name {
  fill: var(--color-fg);
  font-weight: 600;
}
.node > :is(circle, rect) {
  fill: var(--color-surface);
  stroke: var(--color-line-strong);
  stroke-width: 1.5;
}
.wallnode > rect {
  stroke: var(--color-header-bar);
  stroke-width: 2.5;
}
.done .wallnode > rect {
  stroke: var(--color-ok);
}
.off {
  opacity: 0.55;
}
.port {
  fill: var(--color-surface);
  stroke: var(--color-line-strong);
  stroke-width: 2;
}
.cable {
  fill: none;
  stroke: var(--color-line-strong);
  stroke-width: 6;
}
.unknown {
  stroke-dasharray: 4 8;
  stroke-width: 3;
}
.flow {
  fill: none;
  stroke: var(--color-ok);
  stroke-width: 2.5;
  stroke-dasharray: 10 8;
}
@media (prefers-reduced-motion: no-preference) {
  .flow {
    animation: along 1.2s linear infinite;
  }
  .busy .wallnode > rect {
    animation: work 1.4s ease-in-out infinite;
  }
}
@keyframes along {
  to {
    stroke-dashoffset: -18;
  }
}
@keyframes work {
  50% {
    stroke-opacity: 0.25;
  }
}
</style>
