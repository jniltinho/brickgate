<script setup>
// An icon that opens a list to choose one from. The popover closes by itself on Esc and on a click outside.
import { ref, useId, useTemplateRef } from 'vue'
import { Check } from 'lucide-vue-next'

defineProps({ label: String, icon: [Object, Function], options: Array, value: String })
const emit = defineEmits(['choose'])
const id = useId()
const button = useTemplateRef('button')
const list = useTemplateRef('list')
const place = ref({})
const open = ref(false)

function position() {
  const r = button.value.getBoundingClientRect()
  place.value = { top: `${r.bottom + 6}px`, right: `${document.documentElement.clientWidth - r.right}px` }
}
function step(by) {
  const all = [...list.value.querySelectorAll('button')]
  all[(all.indexOf(document.activeElement) + by + all.length) % all.length].focus()
}
function choose(v) {
  emit('choose', v)
  list.value.hidePopover()
}
</script>

<template>
  <button
    ref="button"
    type="button"
    class="icon-btn"
    :title="label"
    :aria-label="label"
    aria-haspopup="menu"
    :aria-expanded="open"
    :popovertarget="id"
    @click="position"
  >
    <component :is="icon" class="size-5" />
  </button>
  <div
    :id="id"
    ref="list"
    popover
    role="menu"
    :aria-label="label"
    class="icon-menu"
    :style="place"
    @toggle="open = $event.newState === 'open'"
    @keydown.down.prevent="step(1)"
    @keydown.up.prevent="step(-1)"
  >
    <button
      v-for="o in options"
      :key="o.id"
      type="button"
      role="menuitemradio"
      :aria-checked="o.id === value"
      :autofocus="o.id === value"
      @click="choose(o.id)"
    >
      <span v-if="o.swatch" class="swatch" :data-theme="o.id" aria-hidden="true"><i /><i /><i /></span>
      <span class="flex-1">{{ o.name }}</span>
      <Check v-if="o.id === value" class="size-4" />
    </button>
  </div>
</template>
