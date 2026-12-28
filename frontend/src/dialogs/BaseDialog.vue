<script setup>
// The frame of every dialog: title, close button and, in the slot, its content. It opens when it is created, and its
// owner removes it on "close", whatever closed it (button, Esc or close()). One that is "beside" stands between the
// menu and the page, which stays usable, and asks before it loses what "dirty" says was typed.
import { onMounted, onUnmounted, useId, useTemplateRef } from 'vue'
import { X } from 'lucide-vue-next'
import { t } from '../i18n'
import { mayLeave, panel } from '../panel'

const props = defineProps({ title: String, size: { type: String, default: 'w-[34rem]' }, beside: Boolean, dirty: Function })
const emit = defineEmits(['close'])
const id = useId()
const dialog = useTemplateRef('dialog')
const close = () => dialog.value?.close()
const leave = async () => (!props.beside || (await mayLeave())) && close()
defineExpose({ close, leave })
onMounted(() => {
  if (props.beside) {
    panel.dirty = props.dirty
    dialog.value.show()
  } else dialog.value.showModal()
  // the first field of the form or, without one, the least harmful button
  dialog.value.querySelector('form :is(input, select), [data-first]')?.focus()
})
onUnmounted(() => {
  if (props.beside && panel.dirty === props.dirty) panel.dirty = null
})
</script>

<template>
  <Teleport to="#panel" :disabled="!beside">
    <dialog
      ref="dialog"
      class="dialog section"
      :class="[size, { beside }]"
      :aria-labelledby="id"
      @close="emit('close')"
      @keydown.esc="beside && ($event.preventDefault(), leave())"
    >
      <header class="section-title flex items-center justify-between">
        <h2 :id="id">{{ title }}</h2>
        <button type="button" class="cursor-pointer" :title="t('Close')" :aria-label="t('Close')" @click="leave">
          <X class="size-4" />
        </button>
      </header>
      <slot />
    </dialog>
  </Teleport>
</template>
