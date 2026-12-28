<script setup>
// The network cards of the machine, and which of them no interface uses.
import { computed } from 'vue'
import { config } from '../api'
import { t } from '../i18n'
import { bytes, cards, links, useLinks } from '../links'
import { useList } from '../list'
import ListTools from '../components/ListTools.vue'
import SortHead from '../components/SortHead.vue'
import LinkState from '../components/LinkState.vue'

useLinks()
const used = (card) => config.objects.filter((o) => o.kind === 'interface' && o.data.device === card).map((o) => o.name)
const pages = useList(
  computed(() =>
    cards().map((c) => ({
      id: c.name,
      c,
      sort: { ...c, used: used(c.name).join() },
      text: [c.name, c.mac, ...used(c.name)].join(' ').toLowerCase(),
    })),
  ),
)
</script>

<template>
  <section class="section fill">
    <ListTools v-if="links.known" :list="pages" />
    <div class="scroller" v-if="links.known">
      <table class="list">
        <thead>
          <tr>
            <SortHead :list="pages" by="name">{{ t('Network card') }}</SortHead>
            <th>{{ t('State') }}</th>
            <SortHead :list="pages" by="mac">{{ t('MAC address') }}</SortHead>
            <SortHead :list="pages" by="used">{{ t('Interfaces') }}</SortHead>
            <SortHead :list="pages" by="received">{{ t('Received') }}</SortHead>
            <SortHead :list="pages" by="sent">{{ t('Sent') }}</SortHead>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ c } in pages.shown.value" :key="c.name">
            <td class="font-semibold">{{ c.name }}</td>
            <td><LinkState :link="c" /></td>
            <td>{{ c.mac }}</td>
            <td>
              <template v-if="used(c.name).length">{{ used(c.name).join(', ') }}</template>
              <span v-else class="text-fg-muted">{{ t('Unused') }}</span>
            </td>
            <td>{{ bytes(c.received) }}</td>
            <td>{{ bytes(c.sent) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="p-3 text-fg-muted">{{ t('The cards are shown when the agent of the firewall is running.') }}</p>
  </section>
</template>
