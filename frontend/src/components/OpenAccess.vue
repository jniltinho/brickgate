<script setup>
// The console was opened to every address at the machine: the way back to who reached it before.
import { computed, ref } from 'vue'
import { ShieldAlert } from 'lucide-vue-next'
import { api, byId, canChange, loadConfig, nameOf } from '../api'
import { t } from '../i18n'
import { toast } from '../toast'
import BusyIcon from './BusyIcon.vue'

const o = computed(() => byId('console'))
const opened = computed(() => !!o.value?.data.before?.length && o.value.data.networks.includes('net:any'))
const names = computed(() => o.value.data.before.map(nameOf).join(', '))
const busy = ref(false)
const error = ref('')

async function restrict() {
  busy.value = true
  error.value = ''
  try {
    const { kind, name, comment, version, data } = o.value
    const { before, ...rest } = data
    await api('PUT', '/objects/console', {
      kind,
      name,
      comment,
      version,
      data: { ...rest, networks: before, allow_any: before.includes('net:any') },
    })
    await loadConfig()
    toast(t('The console is restricted again'))
  } catch (e) {
    error.value = e.issues?.[0]?.message || e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div v-if="opened" class="flex items-start gap-3 border-b border-err bg-err-soft px-3 py-2 text-fg" role="status">
    <ShieldAlert class="mt-0.5 size-4 flex-none text-err" aria-hidden="true" />
    <div class="min-w-0 flex-1">
      <p class="font-semibold">{{ t('This console is open to every address, also from the Internet') }}</p>
      <p>{{ t('It was opened at the machine. Before that only these networks reached it: {names}', { names }) }}</p>
      <p v-if="error" class="text-err" role="alert">{{ error }}</p>
    </div>
    <button v-if="canChange()" type="button" class="btn btn-main btn-icon flex-none" :disabled="busy" @click="restrict">
      <BusyIcon :busy="busy" />{{ t('Return to the restriction') }}
    </button>
  </div>
</template>
