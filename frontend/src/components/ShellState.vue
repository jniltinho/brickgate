<script setup>
// SSH on or off, and what its server does now. The switch acts at once, as those of the lists.
import { ref } from 'vue'
import { api, byId, canChange, loadConfig } from '../api'
import { t } from '../i18n'
import { loadShell, shell } from '../shell'
import { toast, toastError } from '../toast'
import ToggleSwitch from './ToggleSwitch.vue'

const busy = ref(false)
const on = () => !byId('shell').data.off
const root = { no: 'root never signs in', keys: 'root signs in only with a key', yes: 'root signs in in every way' }
const said = () => [
  shell.passwords ? t('Passwords are accepted') : t('Passwords are refused'),
  shell.keys ? t('Public keys are accepted') : t('Public keys are refused'),
  t(root[shell.root] || root.keys),
]
async function change() {
  busy.value = true
  try {
    const { id, kind, name, comment, version, data } = byId('shell')
    await api('PUT', `/objects/${id}`, { kind, name, comment, version, data: { ...data, off: on() } })
    await loadConfig()
    toast(on() ? t('SSH was turned on') : t('SSH was turned off'))
    loadShell()
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="section flex items-center gap-3 px-3 py-2">
    <ToggleSwitch :on="on()" :label="t('SSH')" :disabled="busy || !canChange()" @click="change" />
    <div>
      <b>{{ on() ? t('SSH is on') : t('SSH is off') }}</b>
      <p class="text-fg-muted">
        <template v-if="!shell.known">{{ t('The state of SSH is shown when the agent of the firewall is running.') }}</template>
        <template v-else-if="!shell.installed">{{ t('The SSH server is not installed on this machine.') }}</template>
        <template v-else-if="!shell.running">{{ t('The SSH server is not running.') }}</template>
        <template v-else>{{ said().join(', ') }}.</template>
      </p>
    </div>
  </section>
</template>
