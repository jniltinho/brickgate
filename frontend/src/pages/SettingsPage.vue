<script setup>
// The boxes of a settings page.
import { onMounted, ref } from 'vue'
import { canChange } from '../api'
import { settings } from '../kinds'
import { loadShell } from '../shell'
import { every, loadUsage } from '../usage'
import { useVPN } from '../openvpn'
import SettingsBox from '../components/SettingsBox.vue'
import ResolverCache from '../components/ResolverCache.vue'
import ShellPasswords from '../components/ShellPasswords.vue'
import ShellState from '../components/ShellState.vue'
import UsageState from '../components/UsageState.vue'
import OpenVPNState from '../components/OpenVPNState.vue'

const props = defineProps({ kind: String })
if (props.kind === 'vpn') useVPN()
if (props.kind === 'usage') every(5000, loadUsage)
if (props.kind === 'shell') onMounted(loadShell)
const boxes = settings[props.kind] || [{ kind: props.kind }]
const browsing = ref('') // one list of objects for all the boxes
</script>

<template>
  <!-- the four boxes of the shell, one under the other, are higher than a Full HD window -->
  <div :class="kind === 'shell' ? 'setpair' : 'max-w-5xl space-y-3'">
    <ShellState v-if="kind === 'shell'" class="col-span-full" />
    <SettingsBox v-for="b in boxes" :key="b.label" :box="b" :browsing="browsing" @browse="browsing = $event">
      <OpenVPNState v-if="kind === 'vpn'" />
      <UsageState v-if="kind === 'usage'" guide />
    </SettingsBox>
    <ResolverCache v-if="kind === 'dns' && canChange()" />
    <ShellPasswords v-if="kind === 'shell' && canChange()" />
  </div>
</template>
