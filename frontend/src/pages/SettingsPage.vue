<script setup>
// The boxes of a settings page.
import { onMounted, ref } from 'vue'
import { byId, canChange } from '../api'
import { t } from '../i18n'
import { settings } from '../kinds'
import { loadIPS } from '../ips'
import { loadShell } from '../shell'
import { every, loadUsage } from '../usage'
import { useVPN, vpn } from '../openvpn'
import { useWireGuard, wireguard } from '../wireguard'
import SettingsBox from '../components/SettingsBox.vue'
import IPSAccount from '../components/IPSAccount.vue'
import IPSState from '../components/IPSState.vue'
import MailState from '../components/MailState.vue'
import OpenAccess from '../components/OpenAccess.vue'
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
if (props.kind === 'ips') every(3000, loadIPS)
if (props.kind === 'shell') onMounted(loadShell)
const boxes = settings[props.kind] || [{ kind: props.kind }]
const browsing = ref('') // one list of objects for all the boxes
</script>

<template>
  <!-- the four boxes of the shell, one under the other, are higher than a Full HD window -->
  <div :class="{ shell: 'setpair', themes: '' }[kind] ?? 'max-w-5xl space-y-3'">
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
      <IPSState v-if="kind === 'ips'" />
    </SettingsBox>
    <IPSAccount v-if="kind === 'ips'" />
    <section v-if="kind === 'ips'" class="section" :aria-label="t('What it does not see')">
      <h2 class="section-title">{{ t('What it does not see') }}</h2>
      <ul class="list-disc space-y-1 py-2 pr-3 pl-8">
        <li>{{ t('The content of TLS, such as HTTPS: only the start of the connection is not encrypted.') }}</li>
        <li>{{ t('Traffic that a firewall rule blocks, and the connections to this firewall itself.') }}</li>
        <li>{{ t('Traffic between two hosts of one network: it does not pass here.') }}</li>
        <li>{{ t('An attack that is cut in pieces in a protocol it does not know.') }}</li>
        <li>{{ t('An attack that no rule in use describes. The community rules are few.') }}</li>
      </ul>
    </section>
    <ResolverCache v-if="kind === 'dns' && canChange()" />
    <UplinkState v-if="kind === 'uplinks'" />
    <MailState v-if="kind === 'notifications'" />
    <ShellPasswords v-if="kind === 'shell' && canChange()" />
  </div>
</template>
