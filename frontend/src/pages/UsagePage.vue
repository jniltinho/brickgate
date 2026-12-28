<script setup>
// What fills the network now: applications and hosts of one interface.
import { computed, ref, watch } from 'vue'
import { api } from '../api'
import { countryName } from '../countries'
import { t } from '../i18n'
import { bits, bytes, number } from '../links'
import { useList } from '../list'
import { every, usage, useUsage } from '../usage'
import HostLink from '../components/HostLink.vue'
import ListTools from '../components/ListTools.vue'
import LoadingState from '../components/LoadingState.vue'
import SortHead from '../components/SortHead.vue'
import UsageBar from '../components/UsageBar.vue'
import UsageHead from '../components/UsageHead.vue'

const { chosen, set } = useUsage()
const now = ref(null)
const error = ref('')
const side = ref('local')
const list = useList(
  computed(() =>
    (now.value?.list || [])
      .filter((h) => !side.value || h.local === (side.value === 'local'))
      .map((h) => ({ id: h.address, h, sort: h, text: `${h.name} ${h.address} ${countryName(h.country)}`.toLowerCase() })),
  ),
)
async function load() {
  const of = chosen.value
  if (!of || usage.state !== 'active') return (now.value = null)
  try {
    const x = await api('GET', `/usage/${of}/now`, undefined, true)
    if (of !== chosen.value) return
    now.value = x
    error.value = ''
  } catch (e) {
    now.value = null
    error.value = e.message
  }
}
every(3000, load)
watch([chosen, () => usage.state], load)
const top = computed(() => Math.max(1, ...(now.value?.list || []).map((h) => h.rate)))
const most = computed(() => now.value?.applications[0]?.rate || 1)
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-3">
    <section class="section">
      <UsageHead :chosen="chosen" @choose="set({ interface: $event })" />
      <p v-if="error" class="px-3 py-2 text-err" role="alert">{{ error }}</p>
      <dl v-if="now?.at" class="flex flex-wrap gap-x-10 gap-y-1 px-3 py-2">
        <div>
          <dt class="text-fg-muted">{{ t('Traffic now') }}</dt>
          <dd class="text-lg font-semibold tabular-nums">{{ bits(now.rate) }}</dd>
        </div>
        <div>
          <dt class="text-fg-muted">{{ t('Hosts') }}</dt>
          <dd class="text-lg font-semibold tabular-nums">{{ number(now.hosts) }}</dd>
        </div>
        <div>
          <dt class="text-fg-muted">{{ t('Flows') }}</dt>
          <dd class="text-lg font-semibold tabular-nums">
            <RouterLink :to="{ path: '/reporting/usage-flows', query: { interface: chosen } }" class="linkbtn">{{
              number(now.flows)
            }}</RouterLink>
          </dd>
        </div>
        <p v-if="now.full || now.dropped" class="self-center text-warn">
          {{ t('There is more than can be counted here: the numbers may be incomplete.') }}
        </p>
      </dl>
    </section>
    <LoadingState v-if="usage.state === 'active' && !now?.at && !error" />
    <div v-if="now?.at" class="pair-of-lists">
      <section class="section fill">
        <h2 class="section-title">{{ t('Applications') }}</h2>
        <div class="scroller">
          <table class="list">
            <thead>
              <tr>
                <th>{{ t('Application') }}</th>
                <th>{{ t('Now') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in now.applications" :key="a.name">
                <td>
                  <RouterLink
                    :to="{ path: '/reporting/usage-flows', query: { interface: chosen, application: a.name } }"
                    class="linkbtn max-w-40 truncate text-left"
                    >{{ a.name }}</RouterLink
                  >
                </td>
                <td class="w-36">
                  <UsageBar :part="a.rate / most">{{ bits(a.rate) }}</UsageBar>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="!now.applications.length" class="p-3 text-fg-muted">{{ t('No traffic in the last seconds.') }}</p>
      </section>
      <section class="section fill">
        <ListTools :list="list" :title="t('Hosts')">
          <select v-model="side" class="field" :aria-label="t('Which hosts')">
            <option value="local">{{ t('Hosts inside') }}</option>
            <option value="remote">{{ t('Hosts outside') }}</option>
            <option value="">{{ t('All hosts') }}</option>
          </select>
        </ListTools>
        <div class="scroller">
          <table class="list">
            <thead>
              <tr>
                <SortHead :list="list" by="address">{{ t('Host') }}</SortHead>
                <SortHead :list="list" by="rate">{{ t('Now') }}</SortHead>
                <SortHead :list="list" by="sent">{{ t('Sent') }}</SortHead>
                <SortHead :list="list" by="received">{{ t('Received') }}</SortHead>
                <SortHead :list="list" by="flows">{{ t('Flows') }}</SortHead>
              </tr>
            </thead>
            <tbody>
              <tr v-for="{ h } in list.shown.value" :key="h.address">
                <td><HostLink :address="h.address" :name="h.name" :country="h.country" :inter="chosen" /></td>
                <td class="w-44">
                  <UsageBar :part="h.rate / top">{{ bits(h.rate) }}</UsageBar>
                </td>
                <td class="tabular-nums">{{ bytes(h.sent) }}</td>
                <td class="tabular-nums">{{ bytes(h.received) }}</td>
                <td class="tabular-nums">{{ number(h.flows) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="!list.found.value.length" class="p-3 text-fg-muted">{{ t('Nothing found.') }}</p>
      </section>
    </div>
  </div>
</template>
