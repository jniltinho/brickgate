<script setup>
// One's own second factor: turned on in steps, turned off with a code.
import { ref, useTemplateRef } from 'vue'
import { ShieldCheck } from 'lucide-vue-next'
import { api, checkSession, session } from '../api'
import { t } from '../i18n'
import { toast } from '../toast'
import FactorSetUp from '../components/FactorSetUp.vue'
import BaseDialog from './BaseDialog.vue'
import ConfirmDialog from './ConfirmDialog.vue'

const emit = defineEmits(['close'])
const had = session.account.second_factor
const code = ref('')
const dialog = useTemplateRef('dialog')
async function off() {
  await api('DELETE', '/second-factor', { code: code.value })
  toast(t('The second factor was turned off'))
  await checkSession()
}
</script>

<template>
  <ConfirmDialog v-if="had" :title="t('Turn off the second factor')" :confirm="t('Turn off')" danger :action="off" @close="emit('close')">
    <p>{{ t('The second factor is on. For another telephone turn it off and on again.') }}</p>
    <label for="factor-code" class="mb-1 block font-semibold">{{ t('Code of the application, or a recovery code') }}</label>
    <input id="factor-code" v-model.trim="code" class="field w-60 font-mono" autocomplete="one-time-code" maxlength="24" />
  </ConfirmDialog>
  <BaseDialog v-else ref="dialog" :title="t('Second factor')" :subtitle="session.account.username" size="w-[42rem]" @close="emit('close')">
    <template #icon><ShieldCheck class="size-5" aria-hidden="true" /></template>
    <FactorSetUp @done="dialog.close()">
      <button type="button" class="btn" @click="dialog.close()">{{ t('Cancel') }}</button>
    </FactorSetUp>
  </BaseDialog>
</template>
