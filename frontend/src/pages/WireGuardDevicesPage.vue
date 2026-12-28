<script setup>
// The devices that connect with WireGuard, and when each was last heard.
import { computed, ref } from 'vue'
import { FileDown, Plus, Trash2, TriangleAlert } from 'lucide-vue-next'
import { api, canChange } from '../api'
import { t, when } from '../i18n'
import { bytes } from '../links'
import { useList } from '../list'
import { toast } from '../toast'
import { loadWireGuard, useWireGuard, wireguard } from '../wireguard'
import ActionsMenu from '../components/ActionsMenu.vue'
import ListTools from '../components/ListTools.vue'
import SortHead from '../components/SortHead.vue'
import VPNState from '../components/VPNState.vue'
import ConfirmDialog from '../dialogs/ConfirmDialog.vue'
import WireGuardDeviceDialog from '../dialogs/WireGuardDeviceDialog.vue'

useWireGuard()
const making = ref(null) // {} for a new device, or the one that gets another file
const deleting = ref(null)
const list = useList(
  computed(() =>
    wireguard.devices.map((x) => ({
      id: x.id,
      x,
      sort: x,
      text: `${x.username} ${x.name} ${x.ipv4} ${x.ipv6} ${x.heard_from}`.toLowerCase(),
    })),
  ),
)
const closed = { account: 'Its user is off', profile: 'Its user has no VPN profile' }
async function remove() {
  await api('DELETE', `/wireguard/devices/${deleting.value.id}`)
  toast(t('{name} was deleted', { name: deleting.value.name }))
  loadWireGuard()
}
const actions = (x) =>
  !canChange()
    ? []
    : [
        { label: t('New file'), icon: FileDown, run: () => (making.value = x) },
        { label: t('Delete'), icon: Trash2, danger: true, run: () => (deleting.value = x) },
      ]
</script>

<template>
  <section class="section fill">
    <VPNState kind="wireguard" :state="wireguard" />
    <p class="border-b border-line px-3 py-2 text-fg-muted">
      {{ t('WireGuard asks for no password: who has the device is in. Delete a lost one at once.') }}
      {{ t('What a device reaches is in the VPN profiles of its user.') }}
      <RouterLink to="/remote-access/profiles" class="linkbtn">{{ t('Profiles') }}</RouterLink>
    </p>
    <ListTools :list="list">
      <button v-if="canChange()" type="button" class="btn btn-main btn-icon" @click="making = {}">
        <Plus class="size-4" aria-hidden="true" />{{ t('New device') }}
      </button>
    </ListTools>
    <div class="scroller" v-if="wireguard.devices.length">
      <table class="list">
        <thead>
          <tr>
            <th class="w-28">{{ t('Actions') }}</th>
            <SortHead :list="list" by="name">{{ t('Device') }}</SortHead>
            <SortHead :list="list" by="username">{{ t('User') }}</SortHead>
            <SortHead :list="list" by="ipv4">{{ t('VPN addresses') }}</SortHead>
            <SortHead :list="list" by="heard_at">{{ t('Last heard') }}</SortHead>
            <SortHead :list="list" by="heard_from">{{ t('From') }}</SortHead>
            <SortHead :list="list" by="received">{{ t('Received') }}</SortHead>
            <SortHead :list="list" by="sent">{{ t('Sent') }}</SortHead>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ x } in list.shown.value" :key="x.id">
            <td><ActionsMenu :of="x.name" :actions="actions(x)" /></td>
            <td>
              <div class="font-semibold">{{ x.name }}</div>
              <div v-if="x.closed" class="text-warn">{{ t(closed[x.closed]) }}</div>
            </td>
            <td>{{ x.username }}</td>
            <td>
              <div>{{ x.ipv4 }}</div>
              <div>{{ x.ipv6 }}</div>
            </td>
            <td>
              <div class="whitespace-nowrap">{{ x.heard_at ? when(x.heard_at) : t('Never') }}</div>
              <div v-if="x.forgotten" class="flex items-center gap-1 text-warn">
                <TriangleAlert class="size-4 flex-none" aria-hidden="true" />{{ t('Silent for more than 90 days') }}
              </div>
            </td>
            <td>{{ x.heard_from }}</td>
            <td>{{ bytes(x.received) }}</td>
            <td>{{ bytes(x.sent) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else-if="wireguard.known" class="p-3 text-fg-muted">{{ t('No device yet.') }}</p>
    <WireGuardDeviceDialog v-if="making" :device="making" @saved="loadWireGuard" @close="making = null" />
    <ConfirmDialog
      v-if="deleting"
      :title="t('Delete {name}', { name: deleting.name })"
      :confirm="t('Delete')"
      danger
      :action="remove"
      @close="deleting = null"
    >
      <p>{{ t('Its connections end at once, and its file never works again.') }}</p>
    </ConfirmDialog>
  </section>
</template>
