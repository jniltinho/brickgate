<script setup>
// The frame of every dialog: title, close button and, in the slot, its content. It opens when it is created, and its
// owner removes it on "close", whatever closed it (button, Esc or close()).
import { onMounted, useId, useTemplateRef } from 'vue'
import { X } from 'lucide-vue-next'
import { t } from '../i18n'

defineProps({ title: String, size: { type: String, default: 'w-[34rem]' } })
const emit = defineEmits(['close'])
const id = useId()
const dialog = useTemplateRef('dialog')
const close = () => dialog.value.close()
defineExpose({ close })
onMounted(() => {
  dialog.value.showModal()
  // the first field of the form or, without one, the least harmful button
  dialog.value.querySelector('form :is(input, select), [data-first]')?.focus()
})
</script>

<template>
  <dialog ref="dialog" class="dialog section" :class="size" :aria-labelledby="id" @close="emit('close')">
    <header class="section-title flex items-center justify-between">
      <h2 :id="id">{{ title }}</h2>
      <button type="button" class="cursor-pointer" :title="t('Close')" :aria-label="t('Close')" @click="close"><X class="size-4" /></button>
    </header>
    <slot />
  </dialog>
</template>
