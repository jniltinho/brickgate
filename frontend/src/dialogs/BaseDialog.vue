<script setup>
// The frame of every dialog: title, close button and, in the slot, its content. It opens when it is created, and its
// owner removes it on "close", whatever closed it (button, Esc or close()). A form gives "dirty", which tells whether it
// has changes, and is asked about before they are lost.
import { onMounted, onUnmounted, useId, useTemplateRef } from 'vue'
import { X } from 'lucide-vue-next'
import { t } from '../i18n'
import { mayLeave, panel } from '../panel'

const props = defineProps({ title: String, subtitle: String, size: { type: String, default: 'w-[34rem]' }, dirty: Function })
const emit = defineEmits(['close'])
const id = useId()
const dialog = useTemplateRef('dialog')
const under = panel.dirty // of the forms that this one opened over
const close = () => dialog.value?.close()
const leave = async () => (!props.dirty || (await mayLeave(props.dirty))) && close()
defineExpose({ close, leave })
onMounted(() => {
  if (props.dirty) panel.dirty = () => props.dirty() || under?.()
  dialog.value.showModal()
  // the first field of the form or, without one, the least harmful button
  dialog.value.querySelector('form :is(input, select), [data-first]')?.focus()
})
onUnmounted(() => {
  if (props.dirty) panel.dirty = under
})
</script>

<template>
  <dialog
    ref="dialog"
    class="dialog section"
    :class="size"
    :aria-labelledby="id"
    @close="emit('close')"
    @cancel.self="dirty && ($event.preventDefault(), leave())"
    @keydown.esc.stop="dirty && ($event.preventDefault(), leave())"
  >
    <header class="dialog-head">
      <span v-if="$slots.icon" class="dialog-icon"><slot name="icon" /></span>
      <div class="min-w-0 flex-1">
        <h2 :id="id" class="truncate">{{ title }}</h2>
        <p v-if="subtitle" class="text-fg-muted">{{ subtitle }}</p>
      </div>
      <button type="button" class="icon-btn" :title="t('Close')" :aria-label="t('Close')" @click="leave">
        <X class="size-4" />
      </button>
    </header>
    <slot />
  </dialog>
</template>
