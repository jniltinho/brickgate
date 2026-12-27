<script setup>
// Where an object is used.
import { useTemplateRef } from 'vue'
import { t } from '../i18n'
import { labelOf } from '../kinds'
import UsesList from '../components/UsesList.vue'
import BaseDialog from './BaseDialog.vue'

defineProps({ object: Object })
const emit = defineEmits(['close'])
const dialog = useTemplateRef('dialog')
</script>

<template>
  <BaseDialog ref="dialog" :title="t('Uses of {name}', { name: labelOf(object) })" @close="emit('close')">
    <div class="space-y-3 p-4">
      <UsesList :object="object">
        <template #some>{{ t('It is used by:') }}</template>
        <template #none>{{ t('Nothing uses it.') }}</template>
      </UsesList>
    </div>
    <footer class="dialog-foot">
      <button type="button" class="btn" data-first @click="dialog.close()">{{ t('Close') }}</button>
    </footer>
  </BaseDialog>
</template>
