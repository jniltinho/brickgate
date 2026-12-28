<script setup>
// Who is connected through the VPN now.
import { ref } from 'vue'
import { Unplug } from 'lucide-vue-next'
import { api, canChange } from '../api'
import { t, when } from '../i18n'
import { bytes } from '../links'
import { toast } from '../toast'
import { loadVPN, useVPN, vpn } from '../vpn'
import ActionsMenu from '../components/ActionsMenu.vue'
import VPNState from '../components/VPNState.vue'
import ConfirmDialog from '../dialogs/ConfirmDialog.vue'

useVPN()
const ending = ref(null)
async function end() {
  await api('DELETE', `/vpn/connections/${ending.value.id}`)
  toast(t('The connection of {name} was ended', { name: ending.value.username }))
  loadVPN()
}
const actions = (c) => (canChange() ? [{ label: t('End the connection'), icon: Unplug, danger: true, run: () => (ending.value = c) }] : [])
</script>

<template>
  <section class="section fill">
    <VPNState><template v-if="vpn.known">{{ t('Connected: {n}', { n: vpn.connections.length }) }}</template></VPNState>
    <div class="scroller" v-if="vpn.connections.length">
      <table class="list">
        <thead>
          <tr>
            <th class="w-28">{{ t('Actions') }}</th>
            <th>{{ t('User') }}</th>
            <th>{{ t('From') }}</th>
            <th>{{ t('VPN addresses') }}</th>
            <th>{{ t('Since') }}</th>
            <th>{{ t('Received') }}</th>
            <th>{{ t('Sent') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="c in vpn.connections" :key="c.id">
            <td><ActionsMenu :of="c.username" :actions="actions(c)" /></td>
            <td class="font-semibold">{{ c.username }}</td>
            <td>{{ c.source }}</td>
            <td>
              <div>{{ c.ipv4 }}</div>
              <div>{{ c.ipv6 }}</div>
            </td>
            <td class="whitespace-nowrap">{{ when(Date.parse(c.since)) }}</td>
            <td>{{ bytes(c.received) }}</td>
            <td>{{ bytes(c.sent) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="p-4 text-fg-muted">{{ t('Nobody is connected.') }}</p>
    <ConfirmDialog
      v-if="ending"
      :title="t('End the connection of {name}?', { name: ending.username })"
      :confirm="t('End the connection')"
      danger
      :action="end"
      @close="ending = null"
    >
      <p>{{ t('The client may connect again. To keep somebody out, turn the account off.') }}</p>
    </ConfirmDialog>
  </section>
</template>
