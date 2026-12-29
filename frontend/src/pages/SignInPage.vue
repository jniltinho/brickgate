<script setup>
import { nextTick, ref, useTemplateRef } from 'vue'
import { CircleAlert, Eye, EyeOff, Lock, ShieldCheck, User } from 'lucide-vue-next'
import { api, checkSession } from '../api'
import BrickWall from '../components/BrickWall.vue'
import PreferenceMenus from '../components/PreferenceMenus.vue'
import { t } from '../i18n'

const username = ref('')
const password = ref('')
const code = ref('')
const asked = ref(false) // the password is right, and the account has a second factor
const visible = ref(false)
const capsLock = ref(false)
const error = ref('')
const busy = ref(false)
const secret = useTemplateRef('secret')
const digits = useTemplateRef('digits')
const host = location.hostname
const version = import.meta.env.VITE_VERSION || 'dev' // set by the Makefile, as in the binary

async function signIn() {
  busy.value = true
  error.value = ''
  try {
    await api('POST', '/session', { username: username.value, password: password.value, code: code.value })
    await checkSession()
  } catch (e) {
    if (e.need === 'code') {
      if (asked.value) error.value = e.message
      asked.value = true
    } else {
      error.value = e.message
      asked.value = false
      password.value = ''
    }
    code.value = ''
    await nextTick()
    ;(asked.value ? digits : secret).value.focus()
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="relative h-screen overflow-auto" style="background: var(--paint-page)">
    <BrickWall :refused="!!error" />
    <form class="card" @submit.prevent="signIn">
      <div class="absolute top-2.5 right-2.5 flex gap-0.5"><PreferenceMenus /></div>
      <img src="/favicon.svg" alt="" class="mx-auto size-16" />
      <h1 class="brand mt-3 mb-8 text-center text-[1.75rem] leading-tight font-semibold text-fg-strong">BrickGate</h1>

      <template v-if="asked">
        <label for="code" class="mb-1.5 block font-semibold">{{ t('Code of the application') }}</label>
        <div class="entry">
          <ShieldCheck class="size-5" aria-hidden="true" />
          <input
            id="code"
            ref="digits"
            v-model.trim="code"
            autocomplete="one-time-code"
            autocapitalize="none"
            spellcheck="false"
            maxlength="24"
            required
            :aria-invalid="!!error"
            aria-describedby="sign-in-note"
          />
        </div>
        <p class="mt-2 text-fg-muted">{{ t('Without the telephone type one of the recovery codes.') }}</p>
      </template>
      <template v-else>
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
      </template>
      <div id="sign-in-note" class="min-h-12 py-2.5" aria-live="polite">
        <p v-if="error" class="flex items-center gap-2 text-err">
          <CircleAlert class="size-5 flex-none" /><span class="inline-block first-letter:uppercase">{{ error }}</span>
        </p>
        <p v-else-if="capsLock" class="text-warn">{{ t('Caps Lock is on') }}</p>
      </div>
      <button type="submit" class="submit" :disabled="busy">{{ busy ? t('Signing in…') : t('Sign in') }}</button>
      <button v-if="asked" type="button" class="mt-3 w-full text-link" @click="((asked = false), (password = ''), (error = ''))">
        {{ t('Another user') }}
      </button>
      <p class="foot">
        <span class="truncate">{{ host }}</span><span :title="`${t('Version')} ${version}`">{{ version.replace(/-\d+-g.*/, '') }}</span>
      </p>
    </form>
  </main>
</template>

<style scoped>
.card {
  position: relative;
  width: 25.5rem;
  margin: 10vh auto 2rem;
  padding: 2.5rem 2.25rem 0;
  background: var(--color-surface);
  border: 1px solid var(--color-line);
  border-radius: var(--radius);
  box-shadow:
    4px 4px 0 rgba(0, 0, 0, 0.32),
    0 0.6rem 1.4rem rgba(0, 0, 0, 0.35),
    0 1.8rem 4rem rgba(0, 0, 0, 0.45);
}
.foot {
  display: flex;
  justify-content: space-between;
  gap: 1rem;
  margin: 2rem -2.25rem 0;
  padding: 0.4rem 0.8rem;
  font-size: 0.85rem;
  color: var(--color-fg-muted);
  background: var(--color-surface-2);
  border-top: 1px solid var(--color-line);
}
.entry {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  height: 2.75rem;
  padding: 0 0.35rem 0 0.85rem;
  color: var(--color-fg-muted);
  background: var(--color-field);
  border: 1px solid var(--color-field-line);
  border-radius: var(--radius);
  box-shadow: inset 0 2px 4px rgba(0, 0, 0, 0.08);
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
  height: 2.75rem;
  font-size: 1.1rem;
  font-weight: 600;
  color: var(--color-on-action);
  background: var(--color-action);
  border-radius: var(--radius);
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
