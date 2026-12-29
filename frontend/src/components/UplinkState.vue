<script setup>
// How the uplinks are now, and the last switches between them.
import { ref } from 'vue'
import { api, byId } from '../api'
import { t, when } from '../i18n'
import { every } from '../usage'
import UplinkTable from './UplinkTable.vue'

const state = ref({ uplinks: [], switches: [] })
const reasons = {
  silent: 'It did not answer',
  cable: 'It has no cable',
  gateway: 'It has no gateway',
  return: 'A better one works again',
}
every(5000, async () => {
  try {
    state.value = await api('GET', '/uplinks', undefined, true)
  } catch {
    // the next one tells
  }
})
const name = (id) => byId(id)?.name || t('deleted')
</script>

<template>
  <section class="section" :aria-label="t('State')">
    <h2 class="section-title">{{ t('State') }}</h2>
    <UplinkTable v-if="state.uplinks.length" :uplinks="state.uplinks" full />
    <p v-else class="p-3 text-fg-muted">{{ t('The uplinks are not watched.') }}</p>
  </section>
  <section class="section" :aria-label="t('Switches')">
    <h2 class="section-title">{{ t('Switches') }}</h2>
    <div v-if="state.switches.length" class="scroller max-h-72">
      <table class="list">
        <thead>
          <tr>
            <th>{{ t('Time') }}</th>
            <th>{{ t('Family') }}</th>
            <th>{{ t('From') }}</th>
            <th>{{ t('To') }}</th>
            <th>{{ t('Reason') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="s in state.switches" :key="s.at + s.ipv6">
            <td class="whitespace-nowrap">{{ when(Date.parse(s.at)) }}</td>
            <td>{{ s.ipv6 ? 'IPv6' : 'IPv4' }}</td>
            <td>{{ name(s.from) }}</td>
            <td>{{ name(s.to) }}</td>
            <td>{{ t(reasons[s.reason]) }}<template v-if="s.asked">: {{ s.asked.join(', ') }}</template></td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="p-3 text-fg-muted">{{ t('There was none yet.') }}</p>
  </section>
</template>
