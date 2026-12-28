<script setup>
// What can be done with a row of a list, behind one button. Each action is { label, icon, run, danger }.
import { nextTick, onUnmounted, ref, useId, useTemplateRef } from 'vue'
import { ChevronDown, Copy, FileDown, FileUp, Info, KeyRound, Pencil, Power, PowerOff, RefreshCw, Trash2 } from 'lucide-vue-next'
import { t } from '../i18n'

const tones = new Map([
  [Pencil, 'edit'],
  [Copy, 'link'],
  [Info, 'link'],
  [FileDown, 'add'],
  [FileUp, 'add'],
  [RefreshCw, 'add'],
  [Power, 'add'],
  [PowerOff, 'delete'],
  [KeyRound, 'edit'],
  [Trash2, 'delete'],
])
const props = defineProps({ of: String, label: String, actions: Array })
const id = useId()
const button = useTemplateRef('button')
const list = useTemplateRef('list')
const place = ref({})
const open = ref(false) // the items exist only while the menu is open: a list has hundreds of these

const close = () => list.value?.hidePopover()
async function toggled(e) {
  open.value = e.newState === 'open'
  window[open.value ? 'addEventListener' : 'removeEventListener']('scroll', close, true) // it would stay behind
  if (!open.value) return
  await nextTick()
  const r = button.value.getBoundingClientRect()
  const height = list.value.offsetHeight
  const below = r.bottom + 4 + height < window.innerHeight
  place.value = { left: `${r.left}px`, top: `${below ? r.bottom + 4 : r.top - 4 - height}px` }
  list.value.querySelector('button')?.focus({ preventScroll: true })
}
onUnmounted(() => window.removeEventListener('scroll', close, true))
function step(by) {
  const all = [...list.value.querySelectorAll('button')]
  all[(all.indexOf(document.activeElement) + by + all.length) % all.length].focus()
}
function run(action) {
  close()
  action.run()
}
</script>

<template>
  <button
    v-if="props.actions.length"
    ref="button"
    type="button"
    class="btn actions-btn"
    :aria-label="t('Actions of {name}', { name: of })"
    aria-haspopup="menu"
    :aria-expanded="open"
    :popovertarget="id"
  >
    {{ label || t('Actions') }}<ChevronDown class="size-3.5" aria-hidden="true" />
  </button>
  <div
    :id="id"
    ref="list"
    popover
    role="menu"
    :aria-label="t('Actions of {name}', { name: of })"
    class="icon-menu actions-menu"
    :style="place"
    @toggle="toggled"
    @keydown.down.prevent="step(1)"
    @keydown.up.prevent="step(-1)"
  >
    <template v-if="open">
      <button v-for="a in props.actions" :key="a.label" type="button" role="menuitem" :class="{ danger: a.danger }" @click="run(a)">
        <component :is="a.icon" class="size-4 flex-none" :class="`tone-${tones.get(a.icon) || 'link'}`" aria-hidden="true" /><span
          class="flex-1"
          >{{ a.label }}</span
        >
      </button>
    </template>
  </div>
</template>
