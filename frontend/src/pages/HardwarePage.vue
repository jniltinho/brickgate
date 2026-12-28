<script setup>
// The network cards of the machine, and which of them no interface uses.
import { config } from '../api'
import { t } from '../i18n'
import { bytes, cards, links, useLinks } from '../links'
import LinkState from '../components/LinkState.vue'

useLinks()
const used = (card) => config.objects.filter((o) => o.kind === 'interface' && o.data.device === card).map((o) => o.name)
</script>

<template>
  <section class="section fill">
    <div class="scroller" v-if="links.known">
      <table class="list">
        <thead>
          <tr>
            <th>{{ t('Network card') }}</th>
            <th>{{ t('State') }}</th>
            <th>{{ t('MAC address') }}</th>
            <th>{{ t('Interfaces') }}</th>
            <th>{{ t('Received') }}</th>
            <th>{{ t('Sent') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="c in cards()" :key="c.name">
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
    <p v-else class="p-4 text-fg-muted">{{ t('The cards are shown when the agent of the firewall is running.') }}</p>
  </section>
</template>
