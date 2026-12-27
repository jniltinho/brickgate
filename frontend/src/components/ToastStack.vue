<script setup>
import { nextTick, useTemplateRef, watch } from 'vue'
import { CircleCheck, TriangleAlert, X } from 'lucide-vue-next'
import { t } from '../i18n'
import { dismiss, toasts } from '../toast'

// a popover, shown again with each message: only so it is over a dialog that is open
const stack = useTemplateRef('stack')
watch(
  () => toasts.at(-1)?.id,
  async (id) => {
    await nextTick()
    stack.value?.hidePopover()
    if (id) stack.value?.showPopover()
  },
)
</script>

<template>
  <div ref="stack" popover="manual" class="toasts" role="status">
    <TransitionGroup name="toast">
      <div v-for="x in toasts" :key="x.id" class="toast" :class="x.kind">
        <component :is="x.kind === 'ok' ? CircleCheck : TriangleAlert" class="mt-0.5 size-4 flex-none" aria-hidden="true" />
        <span class="flex-1 text-fg">{{ x.text }}</span>
        <button type="button" class="cursor-pointer text-fg-muted" :title="t('Close')" :aria-label="t('Close')" @click="dismiss(x.id)">
          <X class="size-4" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
