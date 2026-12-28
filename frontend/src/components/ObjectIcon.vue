<script setup>
// A picture for each kind of object, with its address family: the list is read faster. The drawings are our own; the
// shapes differ, so that they are told apart without colour.
import { computed } from 'vue'
import { byId } from '../api'
import { iconOf } from '../icons'

const props = defineProps({ id: String, kind: String })
const icon = computed(() => iconOf(props.kind ? { kind: props.kind, id: '' } : { ...byId(props.id), id: props.id || '' }, byId))
</script>

<template>
  <svg viewBox="0 0 28 20" class="obj-icon" aria-hidden="true" :data-shape="icon.shape" :data-badge="icon.badge || undefined">
    <g v-if="icon.shape === 'host'">
      <rect x="4.5" y="1.5" width="11" height="17" rx="1.6" class="ic-blue" />
      <path d="M6.5 5h7M6.5 8h7" class="is-white" stroke-width="1.7" />
      <path d="M6.5 11.500h7" class="is-white" stroke-width=".9" />
      <circle cx="10" cy="15.2" r="1.3" class="ic-glass" />
    </g>
    <g v-else-if="icon.shape === 'network'">
      <path d="M5 11.500V17h8.5" fill="none" class="is-gray" stroke-width="1.5" />
      <rect x="1" y="2" width="11" height="8" rx="1" class="ic-blue" />
      <rect x="2.7" y="3.7" width="7.6" height="4.6" class="ic-glass" />
      <rect x="8" y="8.500" width="11" height="8" rx="1" class="ic-blue" />
      <rect x="9.700" y="10.200" width="7.6" height="4.6" class="ic-glass" />
      <path d="M11 18.300h5" class="is-blue" stroke-width="1.4" />
    </g>
    <g v-else-if="icon.shape === 'range'">
      <rect x="1.5" y="2" width="17" height="4.2" rx="1" class="ic-blue" />
      <rect x="1.5" y="7.9" width="17" height="4.2" rx="1" class="ic-teal" />
      <rect x="1.5" y="13.8" width="17" height="4.2" rx="1" class="ic-blue" />
      <path d="M4 4.100h2M4 10h2M4 15.900h2" class="is-white" stroke-width="1.6" />
    </g>
    <g v-else-if="icon.shape === 'globe'">
      <circle cx="10" cy="10" r="8" class="ic-blue" />
      <path
        d="M2 10h16M10 2c-5.5 5-5.5 11 0 16M10 2c5.5 5 5.5 11 0 16M3.5 5.800h13M3.5 14.200h13"
        fill="none"
        class="is-white"
        stroke-width="1"
      />
    </g>
    <g v-else-if="icon.shape === 'folder' || icon.shape === 'services'" stroke-linejoin="round">
      <path
        d="M1 4.500a1.5 1.5 0 0 1 1.5-1.500h5l2 2.200h8a1.5 1.5 0 0 1 1.5 1.500V16a1.5 1.5 0 0 1-1.5 1.500h-15A1.5 1.5 0 0 1 1 16z"
        class="ic-amber"
      />
      <path d="M1 8h18v8a1.5 1.5 0 0 1-1.5 1.500h-15A1.5 1.5 0 0 1 1 16z" class="ic-yellow" />
      <template v-if="icon.shape === 'folder'">
        <rect x="6" y="9.5" width="8" height="4.8" rx=".6" class="ic-blue" />
        <path d="M8 15.700h4" class="is-blue" stroke-width="1.4" />
      </template>
      <g v-else transform="rotate(-45 10 12.7)">
        <path d="M4.500 12.700h11" class="is-blue" stroke-width="1.2" />
        <rect x="5.8" y="10.7" width="3.4" height="4" rx=".8" class="ic-blue" />
        <rect x="10.800" y="10.700" width="3.4" height="4" rx=".8" class="ic-blue" />
      </g>
    </g>
    <g v-else-if="icon.shape === 'service'" transform="rotate(-45 10 10)">
      <path d="M-1 10h6M15 10h6" class="is-gray" stroke-width="1.6" />
      <path d="M4 6.500h3.500a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1H4a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2z" class="ic-blue" />
      <path d="M16 6h-3.500a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1H16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2z" class="ic-blue" />
      <path d="M8.500 8.700h3M8.500 11.300h3" class="is-blue" stroke-width="1.2" />
    </g>
    <g v-else-if="icon.shape === 'card'">
      <rect x="1.5" y="3" width="17" height="14" rx="1.5" class="ic-green" />
      <path d="M5 13.500V9h2V7h6v2h2v4.500z" class="ic-glass" />
      <path d="M7.5 13.500v-2.300M10 13.500v-2.300M12.5 13.500v-2.3" class="is-gray" stroke-width="1" />
    </g>
    <g v-else-if="icon.shape === 'user'">
      <circle cx="10" cy="6" r="4.2" class="ic-blue" />
      <path d="M2 18c0-9 16-9 16 0z" class="ic-blue" />
    </g>
    <g v-else-if="icon.shape === 'clock'">
      <circle cx="10" cy="10" r="8.2" class="ic-blue" />
      <circle cx="10" cy="10" r="6" class="ic-glass" />
      <path d="M10 6v4l2.8 1.800" fill="none" class="is-blue" stroke-width="1.6" stroke-linecap="round" />
    </g>
    <g v-if="icon.badge" class="ic-badge" :transform="`translate(${icon.badge.length > 1 ? 14.5 : 17} 10.5)`">
      <rect x="0" y="0" :width="icon.badge.length > 1 ? 13 : 7.5" height="9" rx="1.5" />
      <!-- the digits are drawn: a text this small depends on the typeface of the theme -->
      <path v-if="icon.badge.includes('4')" transform="translate(1.4 1.4)" d="M3.4 6.2V0L0 4.2h4.8" />
      <path
        v-if="icon.badge.includes('6')"
        :transform="icon.badge.length > 1 ? 'translate(7.3 1.3)' : 'translate(1.5 1.3)'"
        d="M4.2.2C1.5.2.3 2.2.3 4.1a2 2 0 0 0 4.1 0 1.9 1.9 0 0 0-4 0"
      />
    </g>
  </svg>
</template>
