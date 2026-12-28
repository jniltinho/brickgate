<script setup>
// Deletes several objects in one change: all of them, or none when one is in use.
import { t } from '../i18n'
import { labelOf } from '../kinds'
import ConfirmDialog from './ConfirmDialog.vue'

const props = defineProps({ objects: Array, action: Function })
const emit = defineEmits(['close'])
const names = props.objects.map(labelOf) // rules lose their numbers with the deletion
</script>

<template>
  <ConfirmDialog
    :title="t('Delete {n} objects?', { n: names.length })"
    :confirm="t('Delete')"
    danger
    :action="action"
    @close="emit('close')"
  >
    <ul class="max-h-80 list-disc overflow-auto pl-5">
      <li v-for="(name, i) in names" :key="i">{{ name }}</li>
    </ul>
    <p>{{ t('When one of them is in use, none is deleted. They can be brought back from the changelog.') }}</p>
  </ConfirmDialog>
</template>
