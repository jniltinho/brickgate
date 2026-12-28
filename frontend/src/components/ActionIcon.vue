<script setup>
// The coloured picture of an action, told from the plain icon that the lists name. The drawings are our own.
import { computed } from 'vue'
import { Copy, FileDown, FileUp, FileX, Info, KeyRound, Pencil, Power, PowerOff, RefreshCw, ShieldOff, Trash2 } from 'lucide-vue-next'

const props = defineProps({ icon: [Object, Function] })
const drawings = new Map([
  [Pencil, 'edit'],
  [Copy, 'clone'],
  [Trash2, 'delete'],
  [Info, 'info'],
  [KeyRound, 'key'],
  [FileDown, 'down'],
  [FileUp, 'up'],
])
const tones = new Map([
  [RefreshCw, 'add'],
  [Power, 'add'],
  [PowerOff, 'delete'],
  [FileX, 'delete'],
  [ShieldOff, 'delete'],
])
const drawing = computed(() => drawings.get(props.icon))
</script>

<template>
  <svg v-if="drawing" viewBox="0 0 16 16" class="size-4 flex-none" aria-hidden="true" stroke-linejoin="round" stroke-linecap="round">
    <g v-if="drawing === 'edit'">
      <path d="M1.500 2.500h10v11.500h-10z" class="ic-glass is-blue" stroke-width="1.200" />
      <path d="M3.500 5.500h5M3.500 8h3.500M3.500 10.500h2.500" class="is-blue" stroke-width="1" />
      <path d="M6.500 12l.8-3 5.700-5.700 2.200 2.200-5.700 5.700z" class="ic-orange" />
      <path d="M6.500 12l.8-3 2.200 2.200z" class="ic-wood" />
      <path d="M12.200 4.100l1.300-1.300 2.200 2.200-1.300 1.300z" class="ic-red" />
    </g>
    <g v-else-if="drawing === 'clone'">
      <path d="M1.500 1.500h6l2 2v7.500h-8z" class="ic-page is-leaf" stroke-width="1.200" />
      <path d="M6 5h5.500l3 3v6.500H6z" class="ic-page is-leaf" stroke-width="1.200" />
      <path d="M11.500 5v3h3M8 10h4.500M8 12.200h4.500" fill="none" class="is-leaf" stroke-width="1" />
    </g>
    <path v-else-if="drawing === 'delete'" d="M3 3.200l10 9.800M12.800 2.800L3.200 13.200" class="is-red" stroke-width="3" />
    <g v-else-if="drawing === 'info'">
      <circle cx="8" cy="8" r="7" class="ic-blue" />
      <path d="M8 7.500v4M8 4.500v.1" class="is-white" stroke-width="1.900" />
    </g>
    <g v-else-if="drawing === 'key'">
      <path d="M7.500 8.500l6.500-6.500M11.500 4.500l2 2M9.500 6.500l1.500 1.500" class="is-amber" stroke-width="1.900" />
      <circle cx="5" cy="11" r="3.200" class="ic-page is-amber" stroke-width="1.900" />
    </g>
    <g v-else>
      <path d="M2.500 1.500h7l3 3v5h-3v5h-7z" class="ic-glass is-blue" stroke-width="1.200" />
      <path d="M4.500 5h3.500M4.500 7.500h4" class="is-blue" stroke-width="1" />
      <path :d="drawing === 'down' ? 'M8 11h2V8h3v3h2l-3.500 4z' : 'M8 12h2v3h3v-3h2l-3.500-4z'" class="ic-green" />
    </g>
  </svg>
  <component :is="icon" v-else class="size-4 flex-none" :class="`tone-${tones.get(icon) || 'link'}`" aria-hidden="true" />
</template>
