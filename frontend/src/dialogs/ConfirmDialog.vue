<script setup>
// Asks before an action. The action is a promise: a refusal stays in the dialog.
import { ref, useTemplateRef } from 'vue'
import { t } from '../i18n'
import BaseDialog from './BaseDialog.vue'

const props = defineProps({ title: String, confirm: String, cancel: String, danger: Boolean, blocked: Boolean, action: Function })
const emit = defineEmits(['close'])
const error = ref('')
const busy = ref(false)
const dialog = useTemplateRef('dialog')
async function run() {
  busy.value = true
  error.value = ''
  try {
    await props.action()
    dialog.value.close()
  } catch (e) {
    error.value = e.issues?.length ? e.issues.map((i) => [i.name, i.message].filter(Boolean).join(': ')).join('; ') : e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog ref="dialog" :title="title" @close="emit('close')">
    <div class="space-y-3 p-4"><slot /></div>
    <p v-if="error" class="px-4 pb-3 text-err" role="alert">{{ error }}</p>
    <footer class="dialog-foot">
      <button v-if="!blocked" type="button" class="btn" :class="danger ? 'btn-danger' : 'btn-main'" :disabled="busy" @click="run">
        {{ confirm }}
      </button>
      <button type="button" class="btn" data-first @click="dialog.close()">{{ cancel || t('Cancel') }}</button>
    </footer>
  </BaseDialog>
</template>
