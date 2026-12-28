<script setup>
// Who is connected through the VPN now.
import { computed, ref } from 'vue'
import { Unplug } from 'lucide-vue-next'
import { api, canChange } from '../api'
import { t, when } from '../i18n'
import { bytes } from '../links'
import { useList } from '../list'
import ListTools from '../components/ListTools.vue'
import SortHead from '../components/SortHead.vue'
import { toast } from '../toast'
import { loadVPN, useVPN, vpn } from '../openvpn'
import ActionsMenu from '../components/ActionsMenu.vue'
import VPNState from '../components/VPNState.vue'
import ConfirmDialog from '../dialogs/ConfirmDialog.vue'

useVPN()
const ending = ref(null)
const pages = useList(
  computed(() =>
    vpn.connections.map((c) => ({ id: c.id, c, sort: c, text: `${c.username} ${c.source} ${c.ipv4} ${c.ipv6}`.toLowerCase() })),
  ),
)
async function end() {
  await api('DELETE', `/vpn/connections/${ending.value.id}`)
  toast(t('The connection of {name} was ended', { name: ending.value.username }))
  loadVPN()
}
const actions = (c) => (canChange() ? [{ label: t('End the connection'), icon: Unplug, danger: true, run: () => (ending.value = c) }] : [])
</script>

<template>
  <section class="section fill">
    <VPNState kind="vpn" :state="vpn">
      <template v-if="vpn.known">{{ t('Connected: {n}', { n: vpn.connections.length }) }}</template>
    </VPNState>
    <ListTools v-if="vpn.connections.length" :list="pages" />
    <div class="scroller" v-if="vpn.connections.length">
      <table class="list">
        <thead>
          <tr>
            <th class="w-28">{{ t('Actions') }}</th>
            <SortHead :list="pages" by="username">{{ t('User') }}</SortHead>
            <SortHead :list="pages" by="source">{{ t('From') }}</SortHead>
            <SortHead :list="pages" by="ipv4">{{ t('VPN addresses') }}</SortHead>
            <SortHead :list="pages" by="since">{{ t('Since') }}</SortHead>
            <SortHead :list="pages" by="received">{{ t('Received') }}</SortHead>
            <SortHead :list="pages" by="sent">{{ t('Sent') }}</SortHead>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ c } in pages.shown.value" :key="c.id">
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
    <p v-else class="p-3 text-fg-muted">{{ t('Nobody is connected.') }}</p>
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
