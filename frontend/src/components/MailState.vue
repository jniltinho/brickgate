<script setup>
// The password of the mail account, which nothing shows again, a test message and how the last delivery ended.
import { reactive, ref, useId, watch } from 'vue'
import { api, byId, canChange } from '../api'
import { serverText, t, when } from '../i18n'
import { toast } from '../toast'
import { every } from '../usage'
import BusyIcon from './BusyIcon.vue'

const uid = useId() + '-'
const state = reactive({ password: false, waiting: 0, problem: '', at: 0, sent: 0 })
const password = ref('')
const error = ref('')
const busy = ref('')
async function load() {
  try {
    Object.assign(state, { problem: '', at: 0, sent: 0 }, await api('GET', '/notifications', undefined, true))
  } catch {
    // the next one tells
  }
}
every(5000, load)
watch(() => byId('notifications').version, load)
async function run(what, act, done) {
  busy.value = what
  error.value = ''
  try {
    await act()
    toast(done)
  } catch (e) {
    error.value = e.issues?.length ? e.issues.map((i) => i.message).join('; ') : e.message
  } finally {
    busy.value = ''
    load()
  }
}
const save = () =>
  run(
    'save',
    async () => {
      await api('PUT', '/notifications/password', { password: password.value })
      password.value = ''
    },
    t('The password of the mail account was changed'),
  )
const test = () => run('test', () => api('POST', '/notifications/test'), t('The mail server took the test message'))
</script>

<template>
  <section class="section" :aria-label="t('Account and delivery')">
    <h2 class="section-title">{{ t('Account and delivery') }}</h2>
    <form class="setbox wide" novalidate @submit.prevent="save">
      <div class="setform">
        <template v-if="byId('notifications').data.username">
          <label :for="uid + 'password'" class="lbl">{{ t('Password') }}</label>
          <div>
            <input
              :id="uid + 'password'"
              v-model="password"
              type="password"
              class="field w-full"
              autocomplete="new-password"
              maxlength="400"
              :placeholder="state.password ? '•'.repeat(12) : ''"
              :disabled="!canChange()"
            />
            <p class="mt-1 text-fg-muted">
              {{ state.password ? t('There is one. Type another to replace it') : t('There is none for this server and user') }}.
              {{
                t(
                  'It is only for this server and user: after a change of one it is asked again. It is in the encrypted backup, and nothing shows it.',
                )
              }}
            </p>
          </div>
        </template>
        <span class="lbl">{{ t('Last message') }}</span>
        <p>{{ state.sent ? t('Delivered at {at}', { at: when(state.sent) }) : t('None since the console started') }}</p>
        <span class="lbl">{{ t('Waiting') }}</span>
        <div>
          <p>{{ state.waiting }}</p>
          <p class="text-fg-muted">{{ t('While the mail server does not answer, messages wait here for a day') }}</p>
        </div>
        <template v-if="error || state.problem">
          <span class="lbl">{{ t('Problem') }}</span>
          <p class="break-words text-err" role="alert">{{ serverText(error || state.problem) }}</p>
        </template>
      </div>
      <footer v-if="canChange()" class="setfoot">
        <button v-if="byId('notifications').data.username" type="submit" class="btn btn-main btn-icon" :disabled="!!busy || !password">
          <BusyIcon :busy="busy === 'save'" />{{ t('Set the password') }}
        </button>
        <button type="button" class="btn btn-icon" :disabled="!!busy" @click="test">
          <BusyIcon :busy="busy === 'test'" />{{ t('Send a test message') }}
        </button>
      </footer>
    </form>
  </section>
</template>
