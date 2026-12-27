<script setup>
import { nextTick, ref, useTemplateRef } from 'vue'
import { CircleAlert, Eye, EyeOff, Lock, User } from 'lucide-vue-next'
import { api, checkSession } from '../api'
import FirewallScene from '../components/FirewallScene.vue'
import PreferenceMenus from '../components/PreferenceMenus.vue'
import { t } from '../i18n'

const username = ref('')
const password = ref('')
const visible = ref(false)
const capsLock = ref(false)
const error = ref('')
const busy = ref(false)
const secret = useTemplateRef('secret')
const host = location.hostname

async function signIn() {
  busy.value = true
  error.value = ''
  try {
    await api('POST', '/session', { username: username.value, password: password.value })
    await checkSession()
  } catch (e) {
    error.value = e.message
    password.value = ''
    await nextTick()
    secret.value.focus()
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="sign-in">
    <div class="field-side">
      <FirewallScene :refused="!!error" />
      <p class="brand"><img src="/favicon.svg" alt="" class="size-11" />go-astaro</p>
    </div>
    <div class="form-side">
      <div class="flex justify-end gap-1 p-3"><PreferenceMenus /></div>
      <form class="m-auto w-[25rem] pb-20" @submit.prevent="signIn">
        <h1 class="text-[2rem] leading-tight font-semibold text-fg-strong">{{ t('Sign in') }}</h1>
        <p class="mt-1 mb-8 text-fg-muted">{{ t('Firewall at {host}', { host }) }}</p>

        <label for="username" class="mb-1.5 block font-semibold">{{ t('User name') }}</label>
        <div class="entry">
          <User class="size-5" aria-hidden="true" />
          <input id="username" v-model="username" autocomplete="username" autocapitalize="none" spellcheck="false" autofocus required />
        </div>

        <label for="password" class="mt-5 mb-1.5 block font-semibold">{{ t('Password') }}</label>
        <div class="entry">
          <Lock class="size-5" aria-hidden="true" />
          <input
            id="password"
            ref="secret"
            v-model="password"
            :type="visible ? 'text' : 'password'"
            autocomplete="current-password"
            required
            :aria-invalid="!!error"
            aria-describedby="sign-in-note"
            @keyup="capsLock = $event.getModifierState?.('CapsLock') ?? false"
            @blur="capsLock = false"
          />
          <button
            type="button"
            class="icon-btn"
            :aria-label="visible ? t('Hide password') : t('Show password')"
            :title="visible ? t('Hide password') : t('Show password')"
            @click="visible = !visible"
          >
            <component :is="visible ? EyeOff : Eye" class="size-5" />
          </button>
        </div>

        <div id="sign-in-note" class="min-h-12 py-2.5" aria-live="polite">
          <p v-if="error" class="flex items-center gap-2 text-err">
            <CircleAlert class="size-5 flex-none" /><span class="inline-block first-letter:uppercase">{{ error }}</span>
          </p>
          <p v-else-if="capsLock" class="text-warn">{{ t('Caps Lock is on') }}</p>
        </div>
        <button type="submit" class="submit" :disabled="busy">{{ busy ? t('Signing in…') : t('Sign in') }}</button>
        <p class="mt-5 text-fg-muted">{{ t('Every attempt is recorded with your address.') }}</p>
      </form>
    </div>
  </main>
</template>

<style scoped>
.sign-in {
  /* the hue of the theme's action colour, always as dark: white reads on it in every theme */
  --night: oklch(from var(--color-action) 0.21 min(c, 0.065) h);
  display: grid;
  grid-template-columns: 1fr 38rem;
  height: 100vh;
}
.field-side {
  position: relative;
  overflow: hidden;
  background: var(--night);
}
.brand {
  position: absolute;
  top: 2rem;
  left: 2.25rem;
  display: flex;
  align-items: center;
  gap: 0.8rem;
  padding: 0.4rem 0.9rem 0.4rem 0;
  font-size: 1.7rem;
  font-weight: 600;
  color: #fff;
  background: var(--night);
}
.form-side {
  display: flex;
  flex-direction: column;
  overflow: auto;
  background: var(--color-surface);
}
.entry {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  height: 3rem;
  padding: 0 0.35rem 0 0.85rem;
  color: var(--color-fg-muted);
  background: var(--color-field);
  border: 1px solid var(--color-field-line);
  border-radius: 0.4rem;
}
.entry:focus-within {
  border-color: var(--color-focus);
  box-shadow: 0 0 0 1px var(--color-focus);
}
.entry:has([aria-invalid='true']):not(:focus-within) {
  border-color: var(--color-err);
}
.entry input {
  flex: 1;
  min-width: 0;
  height: 100%;
  font-size: 1.1rem;
  color: var(--color-fg);
  background: transparent;
  outline: none; /* the ring is drawn around the whole entry */
}
.submit {
  width: 100%;
  height: 3rem;
  font-size: 1.1rem;
  font-weight: 600;
  color: var(--color-on-action);
  background: var(--color-action);
  border-radius: 0.4rem;
  cursor: pointer;
}
.submit:hover {
  background: var(--color-action-hover);
}
.submit:disabled {
  opacity: 0.7;
  cursor: default;
}
</style>
