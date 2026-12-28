<script setup>
// The three steps to turn on one's own second factor: the picture for the telephone, a first code, the recovery codes.
import { computed, onMounted, ref, useId } from 'vue'
import { Copy, FileDown } from 'lucide-vue-next'
import { encode } from 'uqr'
import { api, download, session } from '../api'
import { t } from '../i18n'
import { toast, toastError } from '../toast'
import BusyIcon from './BusyIcon.vue'
import LoadingState from './LoadingState.vue'

const emit = defineEmits(['done'])
const uid = useId()
const start = ref(null)
const code = ref('')
const codes = ref(null)
const error = ref('')
const busy = ref(false)
// drawn here: the picture is the secret, so no service of the Internet makes it
const picture = computed(() => {
  const { data, size } = encode(start.value.uri, { border: 3 })
  return { size, path: data.flatMap((line, y) => line.flatMap((on, x) => (on ? `M${x} ${y}h1v1h-1z` : []))).join('') }
})
const grouped = computed(() => start.value.secret.match(/.{1,4}/g).join(' '))

async function begin() {
  error.value = ''
  try {
    start.value = await api('POST', '/second-factor')
  } catch (e) {
    error.value = e.message
  }
}
onMounted(begin)

async function finish() {
  busy.value = true
  error.value = ''
  try {
    codes.value = (await api('PUT', '/second-factor', { code: code.value })).recovery_codes
    session.account.second_factor = true
  } catch (e) {
    error.value = e.issues?.[0]?.message || e.message
    code.value = ''
  } finally {
    busy.value = false
  }
}
async function copy() {
  try {
    await navigator.clipboard.writeText(codes.value.join('\n'))
    toast(t('The codes were copied'))
  } catch {
    toastError(new Error(t('The browser did not let it be copied: select it and copy it by hand')))
  }
}
const keep = () =>
  download(new Blob([codes.value.join('\n') + '\n'], { type: 'text/plain' }), `brickgate-${session.account.username}-recovery-codes.txt`)
</script>

<template>
  <div v-if="codes">
    <div class="space-y-3 p-(--pad)">
      <p class="font-semibold">{{ t('The second factor is on. Keep these recovery codes:') }}</p>
      <ul class="grid grid-cols-2 gap-x-6 gap-y-1 rounded-(--radius) border border-line bg-surface-2 p-3 text-center font-mono">
        <li v-for="c in codes" :key="c">{{ c }}</li>
      </ul>
      <p>{{ t('Each one is good for one sign-in without the telephone. They are shown only now.') }}</p>
      <div class="flex gap-2">
        <button type="button" class="btn btn-icon" @click="copy"><Copy class="size-4" />{{ t('Copy') }}</button>
        <button type="button" class="btn btn-icon" @click="keep"><FileDown class="size-4" />{{ t('Save as a file') }}</button>
      </div>
    </div>
    <footer class="dialog-foot">
      <button type="button" class="btn btn-main" @click="emit('done')">{{ t('I kept them') }}</button>
    </footer>
  </div>
  <form v-else-if="start" novalidate autocomplete="off" @submit.prevent="finish">
    <div class="flex gap-5 p-(--pad)">
      <svg
        :viewBox="`0 0 ${picture.size} ${picture.size}`"
        class="size-44 flex-none rounded-(--radius) border border-line bg-white"
        shape-rendering="crispEdges"
        role="img"
        :aria-label="t('Picture with the key')"
      >
        <path :d="picture.path" fill="#000" />
      </svg>
      <div class="min-w-0 flex-1 space-y-3">
        <p>{{ t('Read the picture with an application for codes: Google Authenticator, Aegis, FreeOTP or another.') }}</p>
        <p class="text-fg-muted">
          {{ t('Without a camera type this key:') }}<br /><code class="font-mono text-fg select-all">{{ grouped }}</code>
        </p>
        <div>
          <label :for="uid" class="mb-1 block font-semibold">{{ t('Code of the application') }}</label>
          <input
            :id="uid"
            v-model="code"
            class="field w-36 font-mono tracking-widest"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength="7"
            :aria-invalid="!!error"
          />
        </div>
        <p v-if="error" class="text-err" role="alert">{{ error }}</p>
      </div>
    </div>
    <footer class="dialog-foot">
      <slot />
      <button type="submit" class="btn btn-main btn-icon" :disabled="busy || !code"><BusyIcon :busy="busy" />{{ t('Turn on') }}</button>
    </footer>
  </form>
  <p v-else-if="error" class="p-(--pad) text-err" role="alert">{{ error }}</p>
  <LoadingState v-else />
</template>
