<script setup>
// The addresses that the DHCP server gave and that are in use, and the way from one to a definition of its host.
import { computed, onMounted, ref } from 'vue'
import { Pencil, Plus } from 'lucide-vue-next'
import { api, canChange, config } from '../api'
import { t, when } from '../i18n'
import { useList } from '../list'
import ActionsMenu from '../components/ActionsMenu.vue'
import ListTools from '../components/ListTools.vue'
import LoadingState from '../components/LoadingState.vue'
import SortHead from '../components/SortHead.vue'
import ObjectDialog from '../dialogs/ObjectDialog.vue'

const leases = ref(null)
const error = ref('')
const editing = ref(null)
const load = () =>
  api('GET', '/dhcp/leases').then(
    (x) => ((leases.value = x), (error.value = '')),
    (e) => (error.value = e.message),
  )
onMounted(load)

const number = (a) => (a || '').split('.').reduce((n, x) => n * 256 + Number(x), 0)
const definition = (l) => config.objects.find((o) => o.kind === 'host' && (o.data.macs?.includes(l.mac) || o.data.ipv4 === l.address))
const server = (l) =>
  config.objects.find((o) => o.kind === 'dhcp_server' && number(o.data.from) <= number(l.address) && number(l.address) <= number(o.data.to))
const pages = useList(
  computed(() =>
    (leases.value || []).map((l) => {
      const host = definition(l)
      return {
        id: l.address,
        l,
        host,
        sort: { ...l, address: number(l.address), definition: host?.name },
        text: `${l.address} ${l.mac} ${l.name || ''} ${host?.name || ''}`.toLowerCase(),
      }
    }),
  ),
)
const create = (l) =>
  (editing.value = {
    kind: 'host',
    name: l.name || l.address,
    data: { ipv4: l.address, dhcp: server(l)?.id, macs: [l.mac], names: l.name ? [l.name] : undefined },
  })
const actions = ({ l, host }) => {
  if (!canChange()) return []
  return host
    ? [{ label: t('Edit'), icon: Pencil, run: () => (editing.value = host) }]
    : [{ label: t('New definition from the lease'), icon: Plus, run: () => create(l) }]
}
function close() {
  editing.value = null
  load()
}
</script>

<template>
  <section class="section fill">
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <LoadingState v-else-if="!leases" />
    <template v-else>
      <ListTools v-if="leases.length" :list="pages" />
      <div v-if="leases.length" class="scroller">
        <table class="list">
          <thead>
            <tr>
              <th class="w-28">{{ t('Actions') }}</th>
              <SortHead :list="pages" by="address">{{ t('Address') }}</SortHead>
              <SortHead :list="pages" by="name">{{ t('Name') }}</SortHead>
              <SortHead :list="pages" by="mac">{{ t('MAC address') }}</SortHead>
              <SortHead :list="pages" by="until">{{ t('Until') }}</SortHead>
              <SortHead :list="pages" by="definition">{{ t('Definition') }}</SortHead>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in pages.shown.value" :key="r.id">
              <td><ActionsMenu :of="r.l.name || r.l.address" :actions="actions(r)" /></td>
              <td class="font-semibold">{{ r.l.address }}</td>
              <td>{{ r.l.name }}</td>
              <td>{{ r.l.mac }}</td>
              <td class="whitespace-nowrap">{{ when(Date.parse(r.l.until)) }}</td>
              <td>{{ r.host?.name }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else class="p-3 text-fg-muted">{{ t('No address is leased now.') }}</p>
    </template>
    <ObjectDialog v-if="editing" :object="editing" :choices="['host']" @close="close" />
  </section>
</template>
