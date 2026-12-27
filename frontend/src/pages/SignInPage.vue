<script setup>
import { ref } from 'vue'
import { api, checkSession } from '../api'
import { t } from '../i18n'

const username = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)
async function signIn() {
  busy.value = true
  error.value = ''
  try {
    await api('POST', '/session', { username: username.value, password: password.value })
    await checkSession()
  } catch (e) {
    error.value = e.message
    password.value = ''
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="flex flex-1 items-start justify-center pt-[16vh]">
    <form class="section w-96" @submit.prevent="signIn">
      <h1 class="section-title">{{ t('Sign in') }}</h1>
      <div class="space-y-3 p-4">
        <label class="block"
          >{{ t('User name') }}<input v-model="username" class="field w-full" autocomplete="username" autofocus required
        /></label>
        <label class="block"
          >{{ t('Password') }}<input v-model="password" class="field w-full" type="password" autocomplete="current-password" required
        /></label>
        <p class="min-h-5 text-err" role="alert">{{ error }}</p>
        <button type="submit" class="btn btn-main w-full" :disabled="busy">{{ t('Sign in') }}</button>
      </div>
    </form>
  </main>
</template>
