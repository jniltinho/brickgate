<script setup>
// The code of the account at snort.org, which nothing shows again.
import { ref, useId } from 'vue'
import { api, byId, canChange } from '../api'
import { t } from '../i18n'
import { askIPS, ips, loadIPS } from '../ips'
import { toast, toastError } from '../toast'
import BusyIcon from './BusyIcon.vue'

const id = useId() + '-code'
const guide = 'https://github.com/jniltinho/brickgate/blob/main/docs/intrusion-prevention.md#use-the-rules-of-an-account'
const code = ref('')
const error = ref('')
const busy = ref('')
const used = () => byId('ips').data.source === 'account'
async function set(value) {
  busy.value = value ? 'save' : 'remove'
  error.value = ''
  try {
    await api('PUT', '/ips/code', { code: value })
    code.value = ''
    toast(value ? t('The code was saved') : t('The code was removed'))
    await loadIPS()
    if (value && used() && !['off', 'missing'].includes(ips.state)) await askIPS('rules/fetch').catch(toastError)
  } catch (e) {
    error.value = e.issues?.length ? e.issues.map((i) => i.message).join('; ') : e.message
  } finally {
    busy.value = ''
  }
}
</script>

<template>
  <section class="section" :aria-label="t('Account at snort.org')">
    <h2 class="section-title">{{ t('Account at snort.org') }}</h2>
    <form class="setbox wide" novalidate @submit.prevent="set(code)">
      <div class="setform">
        <label :for="id" class="lbl">{{ t('Code (oinkcode)') }}</label>
        <div>
          <input
            :id="id"
            v-model="code"
            :placeholder="ips.code ? '•'.repeat(40) : ''"
            type="password"
            class="field w-full"
            autocomplete="new-password"
            maxlength="100"
            :aria-invalid="!!error"
            :disabled="!canChange()"
          />
          <p v-if="error" class="mt-1 text-err" role="alert">{{ error }}</p>
          <p v-else-if="ips.known" class="mt-1 text-fg-muted">
            {{ ips.code ? t('A code is saved. Type another to replace it') : t('No code is saved') }}
          </p>
          <p class="mt-1 text-fg-muted">
            {{
              t(
                'Only for the rules of an account, which are more than those of the community. Save the code here, and then choose My account above. It goes only to snort.org, it is in the encrypted backup, and nothing shows it.',
              )
            }}
            <a :href="guide" target="_blank" rel="noopener noreferrer" class="linkbtn">{{ t('How to get one, step by step') }}</a>
          </p>
        </div>
      </div>
      <footer v-if="canChange()" class="setfoot">
        <button type="submit" class="btn btn-main btn-icon" :disabled="!!busy || !code.trim()">
          <BusyIcon :busy="busy === 'save'" />{{ t('Save the code') }}
        </button>
        <button v-if="ips.code" type="button" class="btn btn-icon" :disabled="!!busy" @click="set('')">
          <BusyIcon :busy="busy === 'remove'" />{{ t('Remove the code') }}
        </button>
      </footer>
    </form>
  </section>
</template>
