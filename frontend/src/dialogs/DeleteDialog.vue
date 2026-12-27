<script setup>
// Deletes an object that nothing uses; otherwise shows what uses it.
import { ref } from 'vue'
import { api, loadConfig } from '../api'
import { t } from '../i18n'
import { labelOf } from '../kinds'
import { toast } from '../toast'
import UsesList from '../components/UsesList.vue'
import ConfirmDialog from './ConfirmDialog.vue'

const props = defineProps({ object: Object })
const emit = defineEmits(['close'])
const name = labelOf(props.object) // a rule loses its number with the deletion
const uses = ref(null)
async function erase() {
  await api('DELETE', `/objects/${props.object.id}?version=${props.object.version}`)
  await loadConfig()
  toast(t('{name} was deleted', { name }))
}
</script>

<template>
  <ConfirmDialog
    :title="t('Delete {name}', { name })"
    :confirm="t('Delete')"
    danger
    :blocked="!uses || uses.length > 0"
    :action="erase"
    @close="emit('close')"
  >
    <UsesList :object="object" @loaded="uses = $event">
      <template #some>{{ t('It cannot be deleted while it is used by:') }}</template>
      <template #none>{{ t('Nothing uses it. It can be brought back from the changelog.') }}</template>
    </UsesList>
  </ConfirmDialog>
</template>
