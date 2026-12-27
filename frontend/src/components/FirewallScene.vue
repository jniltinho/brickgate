<script setup>
// The drawing of the sign-in page: traffic reaches a wall and one lane passes. It plays once. A refused sign-in closes
// the opening.
defineProps({ refused: Boolean })

const lane = 50
const gate = 9 // the row left open, at the middle of the drawing
const rows = 20
const wall = { x: 838, brick: 78, gap: 6 }

const bricks = []
for (let row = 0; row < rows; row++) {
  if (row === gate) continue
  // running bond: every other row starts half a brick earlier
  for (let x = wall.x - (row % 2 ? 0 : wall.brick / 2); x < 1000; x += wall.brick + wall.gap) {
    const left = Math.max(x, wall.x)
    bricks.push({ x: left, y: row * lane + 3, w: Math.min(x + wall.brick, 1010) - left, tone: (row * 7 + Math.round(x)) % 3 })
  }
}
// where each lane's packets rest, and when they leave: [row, length, delay in ms]
const packets = [
  [2, 60, 500],
  [4, 34, 150],
  [5, 88, 900],
  [7, 46, 350],
  [11, 70, 700],
  [12, 30, 200],
  [14, 96, 450],
  [16, 40, 1000],
  [17, 64, 100],
]
</script>

<template>
  <svg viewBox="0 0 1000 1000" preserveAspectRatio="xMaxYMid slice" class="scene" aria-hidden="true">
    <line v-for="r in rows" :key="r" x1="-1400" :x2="wall.x" :y1="r * lane - lane / 2" :y2="r * lane - lane / 2" class="lane" />
    <line x1="-1400" x2="1010" :y1="gate * lane + lane / 2" :y2="gate * lane + lane / 2" class="lane lane-open" />
    <rect v-for="(b, i) in bricks" :key="i" :x="b.x" :y="b.y" :width="b.w" :height="lane - 6" rx="3" :class="`brick tone-${b.tone}`" />
    <g v-for="[row, length, delay] in packets" :key="row" class="packet" :style="{ animationDelay: `${delay}ms` }">
      <rect :x="wall.x - length - 6" :y="row * lane + 20" :width="length" height="10" rx="2" class="blocked" />
    </g>
    <g class="packet passing" :class="{ held: refused }">
      <rect :x="wall.x + 30" :y="gate * lane + 19" width="84" height="12" rx="2" class="allowed" />
    </g>
    <rect :x="wall.x" :y="gate * lane + 3" width="180" :height="lane - 6" rx="3" class="shutter" :class="{ closed: refused }" />
  </svg>
</template>

<style scoped>
.scene {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}
.lane {
  stroke: rgba(255, 255, 255, 0.09);
}
.lane-open {
  stroke: rgba(126, 226, 160, 0.4);
}
.tone-0 {
  fill: rgba(255, 255, 255, 0.13);
}
.tone-1 {
  fill: rgba(255, 255, 255, 0.17);
}
.tone-2 {
  fill: rgba(255, 255, 255, 0.21);
}
.blocked {
  fill: #ff8a78;
}
.allowed {
  fill: #7ee2a0;
}
.packet {
  animation: arrive 1.1s cubic-bezier(0.3, 0.1, 0.5, 1) both;
}
.passing {
  animation-duration: 1.9s;
  animation-delay: 1.2s;
  transition: opacity 0.25s;
}
.passing.held {
  opacity: 0;
}
.shutter {
  fill: #ff8a78;
  transform: scaleY(0);
  transform-box: fill-box;
  transform-origin: top;
  transition: transform 0.25s ease-out;
}
.shutter.closed {
  transform: scaleY(1);
}
@keyframes arrive {
  from {
    transform: translateX(-1700px);
  }
}
@media (prefers-reduced-motion: reduce) {
  .packet {
    animation: none;
  }
  .shutter,
  .passing {
    transition: none;
  }
}
</style>
