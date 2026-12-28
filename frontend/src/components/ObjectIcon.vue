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
    <g v-if="icon.shape === 'host'" stroke-linejoin="round">
      <rect x="2" y="2" width="16" height="11" rx="1.2" class="ic-blue" />
      <rect x="4" y="4" width="12" height="7" class="ic-glass" />
      <path d="M8 13h4v3H8zM5.5 16h9v1.800h-9z" class="ic-blue" />
    </g>
    <g v-else-if="icon.shape === 'network'">
      <path d="M10 7v4M4.5 14v-3h11v3" fill="none" class="is-gray" stroke-width="1.6" />
      <rect x="6" y="1.5" width="8" height="6" rx="1" class="ic-blue" />
      <rect x="7.5" y="3" width="5" height="3" class="ic-glass" />
      <rect x="1" y="12.5" width="7" height="5.5" rx="1" class="ic-blue" />
      <rect x="12" y="12.5" width="7" height="5.5" rx="1" class="ic-blue" />
    </g>
    <g v-else-if="icon.shape === 'range'">
      <rect x="1.5" y="2" width="17" height="4.2" rx="1" class="ic-blue" />
      <rect x="1.5" y="7.9" width="17" height="4.2" rx="1" class="ic-teal" />
      <rect x="1.5" y="13.8" width="17" height="4.2" rx="1" class="ic-blue" />
      <path d="M4 4.100h2M4 10h2M4 15.900h2" class="is-white" stroke-width="1.6" />
    </g>
    <g v-else-if="icon.shape === 'globe'">
      <circle cx="10" cy="10" r="8" class="ic-teal" />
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
      <path v-else d="M10 9.2 13.8 12.7 10 16.2 6.2 12.700z" class="ic-purple" />
    </g>
    <g v-else-if="icon.shape === 'service'">
      <path d="M10 1.5 18.5 10 10 18.5 1.5 10z" class="ic-purple" />
      <path d="M6 10h7M10.5 7l3 3-3 3" fill="none" class="is-white" stroke-width="1.8" />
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
