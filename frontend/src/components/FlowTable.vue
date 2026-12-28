<script setup>
// Open flows, with what leads on from them: the host, the log of the firewall, and a new rule.
import { ref } from 'vue'
import { ListPlus, ScrollText } from 'lucide-vue-next'
import { useRouter } from 'vue-router'
import { canChange } from '../api'
import { t } from '../i18n'
import { bits, bytes } from '../links'
import { toLog } from '../usage'
import ActionsMenu from './ActionsMenu.vue'
import HostLink from './HostLink.vue'
import RuleFromFlow from './RuleFromFlow.vue'
import SortHead from './SortHead.vue'

defineProps({ list: Object, inter: String }) // list: of flowRows
const router = useRouter()
const flow = ref(null)
const actions = (f) => [
  { label: t('Firewall log of {name}', { name: f.client.address }), icon: ScrollText, run: () => router.push(toLog(f.client.address)) },
  { label: t('Firewall log of {name}', { name: f.server.address }), icon: ScrollText, run: () => router.push(toLog(f.server.address)) },
  ...(canChange() ? [{ label: t('New rule from this flow…'), icon: ListPlus, run: () => (flow.value = f) }] : []),
]
</script>

<script>
import { countryName } from '../countries'

// flowRows prepares flows for useList
export const flowRows = (flows) =>
  flows.map((f, i) => ({
    id: `${f.protocol} ${f.client.address} ${f.client.port} ${f.server.address} ${f.server.port} ${f.first} ${i}`,
    f,
    sort: { client: f.client.address, server: f.server.address, application: f.application, rate: f.rate, bytes: f.bytes },
    text: `${f.client.name} ${f.client.address} ${f.server.name} ${f.server.address} ${f.server.port} ${f.protocol} ${f.application} ${countryName(f.client.country)} ${countryName(f.server.country)}`.toLowerCase(),
  }))
</script>

<template>
  <table class="list">
    <thead>
      <tr>
        <th class="w-28">{{ t('Actions') }}</th>
        <SortHead :list="list" by="client">{{ t('Client') }}</SortHead>
        <SortHead :list="list" by="server">{{ t('Server') }}</SortHead>
        <th>{{ t('Protocol') }}</th>
        <SortHead :list="list" by="application">{{ t('Application') }}</SortHead>
        <SortHead :list="list" by="rate">{{ t('Now') }}</SortHead>
        <SortHead :list="list" by="bytes">{{ t('Bytes') }}</SortHead>
      </tr>
    </thead>
    <tbody>
      <tr v-for="{ id, f } in list.shown.value" :key="id">
        <td><ActionsMenu :of="`${f.client.address} → ${f.server.address}`" :actions="actions(f)" /></td>
        <td><HostLink :address="f.client.address" :name="f.client.name" :country="f.client.country" :inter="inter" /></td>
        <td><HostLink :address="f.server.address" :name="f.server.name" :country="f.server.country" :inter="inter" /></td>
        <td class="whitespace-nowrap">{{ f.protocol.toUpperCase() }} {{ f.server.port || '' }}</td>
        <td>{{ f.application }}</td>
        <td class="whitespace-nowrap tabular-nums">{{ bits(f.rate) }}</td>
        <td class="whitespace-nowrap tabular-nums">{{ bytes(f.bytes) }}</td>
      </tr>
    </tbody>
  </table>
  <RuleFromFlow v-if="flow" :flow="flow" @close="flow = null" />
</template>
