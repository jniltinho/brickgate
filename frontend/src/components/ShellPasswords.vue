<script setup>
// The passwords of the users of the machine. They go to the machine and are kept nowhere else, so nothing shows them again.
import { ref, useId } from 'vue'
import { Check } from 'lucide-vue-next'
import { api } from '../api'
import { t } from '../i18n'
import { loadShell, shell } from '../shell'
import { toast } from '../toast'
import PasswordField from './PasswordField.vue'

const uid = useId() + '-'
const user = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)
async function save() {
  busy.value = true
  error.value = ''
  try {
    await api('PUT', `/shell/users/${user.value}/password`, { password: password.value })
    toast(t('The password of {name} was changed', { name: user.value }))
    password.value = ''
    loadShell()
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="section" :aria-label="t('Passwords of the shell users')">
    <h2 class="section-title">{{ t('Passwords of the shell users') }}</h2>
    <form class="setbox" novalidate @submit.prevent="save">
      <div class="setform">
        <label :for="uid + 'user'" class="lbl">{{ t('User') }}</label>
        <select :id="uid + 'user'" v-model="user" class="field w-full">
          <option value="" disabled>{{ t('Choose a user') }}</option>
          <option v-for="u in shell.users" :key="u.name" :value="u.name">{{ u.name }}</option>
        </select>
        <label :for="uid + 'password'" class="lbl">{{ t('New password') }}</label>
        <div>
          <PasswordField v-model="password" :input-id="uid + 'password'" :invalid="!!error" />
          <p v-if="error" class="text-err" role="alert">{{ error }}</p>
          <p v-else-if="shell.users.find((u) => u.name === user)?.password === false" class="text-fg-muted">
            {{ t('This user has no password yet') }}
          </p>
        </div>
      </div>
      <p class="setabout">
        {{ t('It is given to the machine at once and is not in the configuration, the backups or the changelog. At least 10 characters.') }}
      </p>
      <footer class="setfoot">
        <button type="submit" class="btn btn-main btn-icon" :disabled="busy || !user || !password">
          <Check class="size-4" />{{ t('Set the password') }}
        </button>
      </footer>
    </form>
  </section>
</template>
