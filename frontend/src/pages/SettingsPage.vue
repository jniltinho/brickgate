<script setup>
// The boxes of a settings page.
import { onMounted, ref } from 'vue'
import { byId, canChange } from '../api'
import { t } from '../i18n'
import { settings } from '../kinds'
import { loadShell } from '../shell'
import { every, loadUsage } from '../usage'
import { useVPN, vpn } from '../openvpn'
import { useWireGuard, wireguard } from '../wireguard'
import SettingsBox from '../components/SettingsBox.vue'
import MailState from '../components/MailState.vue'
import OpenAccess from '../components/OpenAccess.vue'
import RemoteLogState from '../components/RemoteLogState.vue'
import ResolverCache from '../components/ResolverCache.vue'
import ShellPasswords from '../components/ShellPasswords.vue'
import ShellState from '../components/ShellState.vue'
import UplinkState from '../components/UplinkState.vue'
import UsageState from '../components/UsageState.vue'
import VPNState from '../components/VPNState.vue'

const props = defineProps({ kind: String })
if (props.kind === 'vpn') useVPN()
if (props.kind === 'wireguard') useWireGuard()
if (props.kind === 'usage') every(5000, loadUsage)
if (props.kind === 'shell') onMounted(loadShell)
const boxes = settings[props.kind] || [{ kind: props.kind }]
const browsing = ref('') // one list of objects for all the boxes
</script>

<template>
  <!-- the four boxes of the shell, one under the other, are higher than a Full HD window -->
  <div :class="{ shell: 'setpair', notifications: 'setpair', themes: '' }[kind] ?? 'max-w-5xl space-y-3'">
    <ShellState v-if="kind === 'shell'" class="col-span-full" />
    <SettingsBox
      v-for="b in boxes"
      :key="kind === 'console' ? byId(kind).version : b.label"
      :box="b"
      :browsing="browsing"
      @browse="browsing = $event"
    >
      <OpenAccess v-if="kind === 'console'" />
      <VPNState v-if="kind === 'vpn'" kind="vpn" :state="vpn" />
      <VPNState v-if="kind === 'wireguard'" kind="wireguard" :state="wireguard" />
      <UsageState v-if="kind === 'usage'" guide />
    </SettingsBox>
    <ResolverCache v-if="kind === 'dns' && canChange()" />
    <UplinkState v-if="kind === 'uplinks'" />
    <RemoteLogState v-if="kind === 'remotelog'" />
    <MailState v-if="kind === 'notifications'" />
    <ShellPasswords v-if="kind === 'shell' && canChange()" />
  </div>
</template>
