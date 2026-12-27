<script setup>
import { nextTick, ref, useTemplateRef } from 'vue'
import { CircleAlert, Eye, EyeOff, Lock, User } from 'lucide-vue-next'
import { api, checkSession } from '../api'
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
  <main class="flex h-screen flex-col overflow-auto bg-surface">
    <div class="flex justify-end gap-1 p-3"><PreferenceMenus /></div>
    <form class="m-auto w-[22rem] pb-24" @submit.prevent="signIn">
      <h1 class="flex items-center gap-3 text-2xl font-semibold text-fg-strong">
        <img src="/favicon.svg" alt="" class="size-9" />go-astaro
      </h1>
      <!-- one course of a wall with an opening, which a refused sign-in closes -->
      <div class="wall" :class="{ refused: error }" aria-hidden="true"><i v-for="n in 7" :key="n" /></div>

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
      <p class="mt-4 text-center text-fg-muted">{{ host }}</p>
    </form>
  </main>
</template>

<style scoped>
.wall {
  display: flex;
  gap: 0.25rem;
  margin: 1.5rem 0 2rem;
}
.wall i {
  flex: 1;
  height: 0.3rem;
  border-radius: 1px;
  background: var(--color-line);
}
.wall i:nth-child(4) {
  background: var(--color-err);
  transform: scaleX(0);
  transition: transform 0.2s ease-out;
}
.wall.refused i:nth-child(4) {
  transform: none;
}
@media (prefers-reduced-motion: reduce) {
  .wall i {
    transition: none;
  }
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
  height: 2.75rem;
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
