<script setup>
// The preshared key of an IPsec connection: it is only written, nothing shows it again.
import { ref } from 'vue'
import { api } from '../api'
import { t } from '../i18n'
import { loadSites } from '../sites'
import { toast } from '../toast'
import ConfirmDialog from './ConfirmDialog.vue'

const props = defineProps({ site: Object })
const emit = defineEmits(['close'])
const key = ref('')
const shown = ref(false)

function generate() {
  key.value = btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(33))))
  shown.value = true
}
async function act() {
  await api('PUT', `/sites/${props.site.id}/key`, { key: key.value })
  toast(t('The key of {name} was changed', { name: props.site.name }))
  loadSites()
}
</script>

<template>
  <ConfirmDialog :title="t('Preshared key of {name}', { name: site.name })" :confirm="t('Save')" :action="act" @close="emit('close')">
    <label for="site-key" class="mb-1 block">{{ t('Key') }}</label>
    <div class="flex gap-2">
      <input
        id="site-key"
        v-model.trim="key"
        :type="shown ? 'text' : 'password'"
        class="field grow font-mono"
        autocomplete="new-password"
        maxlength="200"
      />
      <button type="button" class="btn" @click="generate">{{ t('Generate') }}</button>
    </div>
    <label class="flex items-center gap-2"><input v-model="shown" type="checkbox" /> {{ t('Show the key') }}</label>
    <p class="text-fg-muted">{{ t('At least 20 characters, the same at both ends. Copy it now: it is not shown again.') }}</p>
  </ConfirmDialog>
</template>
