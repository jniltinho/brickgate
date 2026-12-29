<script setup>
// Intrusion prevention: how it is, what it protects, and where its rules come from.
import { ref } from 'vue'
import { t } from '../i18n'
import { loadIPS } from '../ips'
import { settings } from '../kinds'
import { every } from '../usage'
import IPSAccount from '../components/IPSAccount.vue'
import IPSState from '../components/IPSState.vue'
import SettingsBox from '../components/SettingsBox.vue'

every(3000, loadIPS)
const [protection, rules] = settings.ips
const browsing = ref('')
</script>

<template>
  <div class="setpair">
    <IPSState class="col-span-full" />
    <SettingsBox :box="protection" :browsing="browsing" @browse="browsing = $event" />
    <div class="flex flex-col gap-3">
      <SettingsBox :box="rules" />
      <IPSAccount class="flex flex-1 flex-col" />
    </div>
    <section class="section col-span-full" :aria-label="t('What it does not see')">
      <h2 class="section-title">{{ t('What it does not see') }}</h2>
      <ul class="list-disc columns-1 gap-x-12 py-2.5 pr-3 pl-8 *:mb-1 *:break-inside-avoid xl:columns-2">
        <li>{{ t('The content of TLS, such as HTTPS: only the start of the connection is not encrypted.') }}</li>
        <li>{{ t('Traffic that a firewall rule blocks, and the connections to this firewall itself.') }}</li>
        <li>{{ t('Traffic between two hosts of one network: it does not pass here.') }}</li>
        <li>{{ t('An attack that is cut in pieces in a protocol it does not know.') }}</li>
        <li>{{ t('An attack that no rule in use describes. The community rules are few.') }}</li>
      </ul>
    </section>
  </div>
</template>
