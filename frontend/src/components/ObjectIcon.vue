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
      <path d="M4.500 3l2-2h9l-2 2z" class="ic-light" />
      <path d="M13.500 3l2-2v15l-2 2.500z" class="ic-deep" />
      <rect x="4.500" y="3" width="9" height="15.500" class="ic-blue" />
      <path d="M6 5.700h6M6 8.200h6M6 10.700h6" class="is-white" stroke-width="1.200" />
      <circle cx="11.200" cy="15.500" r="1" class="ic-glass" />
    </g>
    <g v-else-if="icon.shape === 'network'">
      <path d="M9.500 2.500l1.800-1.500h7l-1.800 1.500z" class="ic-light" />
      <path d="M16.500 2.500l1.800-1.500v13l-1.800 2z" class="ic-deep" />
      <rect x="9.500" y="2.500" width="7" height="13.500" class="ic-blue" />
      <path d="M11 5h4M11 7.300h4" class="is-white" stroke-width="1.200" />
      <rect x="1" y="6.500" width="11" height="8.500" rx=".8" class="ic-blue ic-edge" />
      <rect x="2.600" y="8.100" width="7.800" height="5.200" class="ic-glass" />
      <path d="M6.500 15v2.500M3.500 18h6" class="is-blue" stroke-width="1.600" />
    </g>
    <g v-else-if="icon.shape === 'range'">
      <rect x="1.5" y="2" width="17" height="4.2" rx="1" class="ic-blue" />
      <rect x="1.5" y="7.9" width="17" height="4.2" rx="1" class="ic-teal" />
      <rect x="1.5" y="13.8" width="17" height="4.2" rx="1" class="ic-blue" />
      <path d="M4 4.100h2M4 10h2M4 15.900h2" class="is-white" stroke-width="1.6" />
    </g>
    <g v-else-if="icon.shape === 'globe'">
      <circle cx="10" cy="8.500" r="7" class="ic-glass is-blue" stroke-width="1.400" />
      <path
        d="M4.500 5.500c2-3 4.500-3 5.500-2.500s-.5 2 .5 3-1 3-2.500 2.500-3.500-1-3.500-3zM12 8c2-1 3.500 0 3.800 1.500S13.500 14 12 13.500 10.500 9 12 8z"
        class="ic-blue"
      />
      <path d="M10 15.500V18M6 18.500h8" class="is-blue" stroke-width="1.700" />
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
    <g v-else-if="icon.shape === 'list'">
      <path d="M3 1.500h10l4 4v13H3z" class="ic-glass is-blue" stroke-width="1.300" stroke-linejoin="round" />
      <path d="M13 1.500v4h4" class="is-blue" fill="none" stroke-width="1.300" />
      <path d="M5.500 8.500h1.500M5.500 11.500h1.500M5.500 14.500h1.500" class="is-amber" stroke-width="1.700" />
      <path d="M8.500 8.500h6M8.500 11.500h6M8.500 14.500h6" class="is-blue" stroke-width="1.300" />
    </g>
    <g v-else-if="icon.shape === 'service'" transform="rotate(-45 10 10)">
      <path d="M-1 10h6M15 10h6" class="is-gray" stroke-width="1.6" />
      <path d="M4 6.500h3.500a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1H4a2 2 0 0 1-2-2v-3a2 2 0 0 1 2-2z" class="ic-blue" />
      <path d="M16 6h-3.500a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1H16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2z" class="ic-blue" />
      <path d="M8.500 8.700h3M8.500 11.300h3" class="is-blue" stroke-width="1.2" />
    </g>
    <g v-else-if="icon.shape === 'card'">
      <path d="M2.500 1.500v17" class="is-deepgreen" stroke-width="2.200" />
      <path d="M3.600 3.500h14.900v11H3.600z" class="ic-green" />
      <path d="M3.600 3.500h14.900v1.700H3.600z" class="ic-leaf" />
      <path d="M9 12.500V8.500h1.800V7h3.400v1.500H16v4z" class="ic-glass" />
      <path d="M5 16.500h2.500M9 16.500h2.500" class="is-amber" stroke-width="2" />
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
