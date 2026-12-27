<script setup>
// Where an object is used and, when nothing uses it, its deletion.
import { onMounted, ref, useTemplateRef } from 'vue'
import { api, byId, loadConfig } from '../api'
import { t } from '../i18n'
import { labelOf } from '../kinds'

const props = defineProps({ object: Object, remove: Boolean })
const emit = defineEmits(['close'])
const uses = ref(null)
const error = ref('')
const busy = ref(false)
const dialog = useTemplateRef('dialog')
onMounted(async () => {
  dialog.value.showModal()
  try {
    uses.value = await api('GET', `/objects/${encodeURIComponent(props.object.id)}/uses`)
  } catch (e) {
    error.value = e.message
  }
})

async function erase() {
  busy.value = true
  try {
    await api('DELETE', `/objects/${props.object.id}?version=${props.object.version}`)
    await loadConfig()
    dialog.value.close()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <dialog ref="dialog" class="section m-auto w-[34rem] max-w-full text-fg" aria-labelledby="uses-title" @close="emit('close')">
    <h2 id="uses-title" class="section-title">
      {{ remove ? t('Delete {name}', { name: labelOf(object) }) : t('Uses of {name}', { name: labelOf(object) }) }}
    </h2>
    <div class="space-y-3 p-4">
      <p v-if="error" class="text-err" role="alert">{{ error }}</p>
      <template v-if="uses?.length">
        <p>{{ remove ? t('It cannot be deleted while it is used by:') : t('It is used by:') }}</p>
        <ul class="list-disc pl-5">
          <li v-for="u in uses" :key="u.object">{{ labelOf({ ...byId(u.object), id: u.object, kind: u.kind }) }}</li>
        </ul>
      </template>
      <p v-else-if="uses">{{ remove ? t('Nothing uses it. It can be brought back from the changelog.') : t('Nothing uses it.') }}</p>
      <div class="flex justify-end gap-2">
        <button v-if="remove && uses && !uses.length" type="button" class="btn btn-danger" :disabled="busy" @click="erase">
          {{ t('Delete') }}
        </button>
        <button type="button" class="btn" autofocus @click="dialog.close()">{{ remove ? t('Cancel') : t('Close') }}</button>
      </div>
    </div>
  </dialog>
</template>
