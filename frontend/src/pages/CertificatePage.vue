<script setup>
// The certificate that the browser sees, and the upload of another one.
import { computed, onMounted, reactive, ref } from 'vue'
import { api, canChange } from '../api'
import { t, when } from '../i18n'
import { toast } from '../toast'
import ConfirmDialog from '../dialogs/ConfirmDialog.vue'

const now = ref(null)
const error = ref('')
const asking = ref(false)
const busy = ref(false)
const form = reactive({ chain: '', key: '' })
const sources = { own: 'Self-signed, made by this firewall', uploaded: 'Uploaded', settings: 'A file named in the settings of the server' }

async function load() {
  try {
    now.value = await api('GET', '/certificate')
  } catch (e) {
    error.value = e.message
  }
}
onMounted(load)
const facts = computed(() => [
  [t('Origin'), t(sources[now.value.source])],
  [t('Subject'), now.value.subject],
  [t('Issuer'), now.value.issuer],
  [t('Names'), (now.value.names || []).join(', ')],
  [t('Valid until'), now.value.until && when(now.value.until)],
])
async function read(e, key) {
  form[key] = (await e.target.files[0]?.text()) || ''
}
async function save() {
  busy.value = true
  error.value = ''
  try {
    await api('PUT', '/certificate', { ...form })
    toast(t('The certificate is in use for new connections'))
    form.key = form.chain = ''
    await load()
  } catch (e) {
    error.value = e.issues?.length ? e.issues.map((i) => i.message).join('; ') : e.message
  } finally {
    busy.value = false
  }
}
async function remove() {
  await api('DELETE', '/certificate')
  toast(t('The self-signed certificate is in use again'))
  load()
}
</script>

<template>
  <section class="section max-w-4xl">
    <h1 class="section-title">{{ t('Certificate of the console') }}</h1>
    <dl v-if="now" class="grid grid-cols-[12rem_1fr] gap-y-1.5 p-4">
      <template v-for="[label, value] in facts" :key="label">
        <dt class="text-fg-muted">{{ label }}</dt>
        <dd class="break-words">{{ value }}</dd>
      </template>
    </dl>
    <form
      v-if="now && now.source !== 'settings' && canChange()"
      class="grid grid-cols-[12rem_1fr] items-center gap-2 border-t border-line p-4"
      @submit.prevent="save"
    >
      <label for="chain">{{ t('Certificate (PEM), with its chain') }}</label>
      <input id="chain" type="file" accept=".pem,.crt,.cer" @change="read($event, 'chain')" />
      <label for="key">{{ t('Private key (PEM)') }}</label>
      <input id="key" type="file" accept=".pem,.key" @change="read($event, 'key')" />
      <div class="col-start-2 flex gap-2">
        <button type="submit" class="btn btn-main" :disabled="busy || !form.chain || !form.key">{{ t('Upload') }}</button>
        <button v-if="now.source === 'uploaded'" type="button" class="btn" @click="asking = true">
          {{ t('Return to the self-signed one') }}
        </button>
      </div>
    </form>
    <p v-if="error" class="px-4 pb-4 text-err" role="alert">{{ error }}</p>
    <ConfirmDialog
      v-if="asking"
      :title="t('Return to the self-signed certificate?')"
      :confirm="t('Return to the self-signed one')"
      danger
      :action="remove"
      @close="asking = false"
    >
      <p>{{ t('The uploaded certificate and its key are deleted, and browsers may warn about this console.') }}</p>
    </ConfirmDialog>
  </section>
</template>
