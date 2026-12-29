<script setup>
// How the sending of the firewall log goes, and a test message.
import { ref, watch } from 'vue'
import { api, byId, canChange } from '../api'
import { serverText, t, when } from '../i18n'
import { toast } from '../toast'
import { every } from '../usage'
import BusyIcon from './BusyIcon.vue'

const state = ref({})
const error = ref('')
const busy = ref(false)
async function load() {
  try {
    state.value = await api('GET', '/remote-log', undefined, true)
  } catch {
    // the next one tells
  }
}
every(5000, load)
watch(
  () => byId('remotelog').version,
  () => {
    error.value = ''
    load()
  },
)
async function test() {
  busy.value = true
  error.value = ''
  const udp = byId('remotelog').data.protocol === 'udp'
  try {
    await api('POST', '/remote-log/test')
    toast(
      udp ? t('The test message was sent; only the log server knows whether it arrived') : t('The test message was sent to the log server'),
    )
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
    load()
  }
}
</script>

<template>
  <section class="section" :aria-label="t('Delivery')">
    <h2 class="section-title">{{ t('Delivery') }}</h2>
    <div class="setbox wide">
      <div class="setform">
        <span class="lbl">{{ t('Last entry') }}</span>
        <p>{{ state.sent ? t('Sent at {at}', { at: when(state.sent) }) : t('None since the console started') }}</p>
        <template v-if="state.waiting">
          <span class="lbl">{{ t('Waiting') }}</span>
          <div>
            <p>{{ t('Entries since {at}', { at: when(state.waiting) }) }}</p>
            <p class="text-fg-muted">{{ t('They are sent when the log server answers again, unless the log removes them before') }}</p>
          </div>
        </template>
        <template v-if="error || state.problem">
          <span class="lbl">{{ t('Problem') }}</span>
          <p class="break-words text-err" role="alert">{{ serverText(error || state.problem) }}</p>
        </template>
      </div>
      <footer v-if="canChange()" class="setfoot">
        <button type="button" class="btn btn-icon" :disabled="busy" @click="test">
          <BusyIcon :busy="busy" />{{ t('Send a test message') }}
        </button>
      </footer>
    </div>
  </section>
</template>
