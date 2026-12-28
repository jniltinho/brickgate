<script setup>
// The front of the machine as a rack would show it: its lights, its display and the ports, which get their part as the
// setup goes on. Everything on it is also said in the steps, so a screen reader skips it.
defineProps({
  host: String,
  text: String, // second line of the display
  ports: Array, // name, part and whether it is lit
  state: String, // setup, busy, wrong or ready
})
</script>

<template>
  <div class="front" :class="state" aria-hidden="true">
    <div class="ear"><i /><i /></div>
    <img src="/favicon.svg" alt="" class="size-9" />
    <div class="leading-tight">
      <b class="block text-lg">go-astaro</b>
      <span class="small">Firewall</span>
    </div>
    <dl class="lights">
      <div>
        <dt class="led on" />
        <dd>PWR</dd>
      </div>
      <div>
        <dt class="led status" />
        <dd>STAT</dd>
      </div>
    </dl>
    <div class="display">
      <span>{{ host || 'go-astaro' }}</span>
      <span>{{ text }}</span>
    </div>
    <ul class="ports">
      <li v-for="p in ports" :key="p.name" :class="{ lit: p.on }">
        <span class="role">{{ p.part }}</span>
        <svg viewBox="0 0 44 36" class="port">
          <rect x="1" y="1" width="42" height="34" rx="3" />
          <path d="M8 29V13h6V9h5V6h6v3h5v4h6v16z" />
          <circle cx="7" cy="6.5" r="2.5" />
          <circle cx="37" cy="6.5" r="2.5" />
        </svg>
        <span class="small">{{ p.name }}</span>
      </li>
    </ul>
    <div class="ear"><i /><i /></div>
  </div>
</template>

<style scoped>
/* a thing of metal: the same in every theme */
.front {
  --lit: #4ade80;
  display: flex;
  align-items: center;
  gap: 0.9rem;
  height: 7rem;
  color: #f1f5f9;
  background:
    repeating-linear-gradient(90deg, rgba(255, 255, 255, 0.018) 0 1px, transparent 1px 3px),
    linear-gradient(#3a414c, #262b33 12%, #1d2127 88%, #14171b);
  border-bottom: 3px solid var(--color-header-bar);
}
.ear {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  align-self: stretch;
  padding: 0.9rem 0.6rem;
  background: rgba(0, 0, 0, 0.22);
}
.ear i {
  width: 0.7rem;
  height: 0.7rem;
  background: #0c0e11;
  border: 1px solid #59616d;
  border-radius: 50%;
}
.small,
.lights dd,
.role {
  font-size: 0.8rem;
  color: #c3cad4;
}
.lights {
  display: grid;
  gap: 0.35rem;
  margin-left: 0.8rem;
}
.lights div {
  display: flex;
  align-items: center;
  gap: 0.45rem;
}
.led {
  width: 0.6rem;
  height: 0.6rem;
  background: #4b5563;
  border-radius: 50%;
}
.led.on,
.ready .status {
  background: var(--lit);
  box-shadow: 0 0 0.5rem var(--lit);
}
.status {
  background: #fbbf24;
  box-shadow: 0 0 0.5rem #fbbf24;
}
.wrong .status {
  background: #f87171;
  box-shadow: 0 0 0.5rem #f87171;
}
.display {
  display: grid;
  flex: 1;
  align-content: center;
  min-width: 0;
  max-width: 24rem;
  height: 3.9rem;
  padding: 0 0.9rem;
  font-family: var(--font-mono);
  color: #a7f3d0;
  background: #06130f;
  border: 1px solid #59616d;
  border-radius: 3px;
  box-shadow: inset 0 2px 6px #000;
}
.display span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ports {
  display: flex;
  gap: 0.6rem;
  margin-left: auto;
}
.ports li {
  display: grid;
  justify-items: center;
  width: 4.6rem;
}
.ports .small {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
}
.role {
  height: 1.15rem;
  font-weight: 600;
  color: #f1f5f9;
}
.port {
  width: 2.9rem;
}
.port rect {
  fill: #9aa3af;
}
.port path {
  fill: #0c0e11;
}
.port circle {
  fill: #4b5563;
}
.lit .port circle {
  fill: var(--lit);
}
@media (prefers-reduced-motion: no-preference) {
  .busy .status {
    animation: blink 0.8s steps(2, jump-none) infinite;
  }
}
@keyframes blink {
  to {
    opacity: 0.2;
  }
}
</style>
