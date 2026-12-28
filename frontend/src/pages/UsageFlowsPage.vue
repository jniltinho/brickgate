<script setup>
// The open flows of one interface, by host, application and direction. The filter is in the address of the page.
import { computed, reactive, ref, watch } from 'vue'
import { api } from '../api'
import { t } from '../i18n'
import { useList } from '../list'
import { every, usage, useUsage } from '../usage'
import FlowTable, { flowRows } from '../components/FlowTable.vue'
import ListTools from '../components/ListTools.vue'
import UsageHead from '../components/UsageHead.vue'

const { chosen, set, route } = useUsage()
const read = () => ({ host: route.query.host || '', application: route.query.application || '', direction: route.query.direction || '' })
const form = reactive(read())
const flows = ref(null)
const error = ref('')
const list = useList(computed(() => flowRows(flows.value?.list || [])))
let asked = 0
async function load() {
  if (!chosen.value || usage.state !== 'active') return (flows.value = null)
  const n = ++asked
  const q = new URLSearchParams(Object.entries(read()).filter(([, v]) => v))
  try {
    const x = await api('GET', `/usage/${chosen.value}/flows?${q}`, undefined, true)
    if (n !== asked) return // another filter meanwhile
    flows.value = x
    error.value = ''
  } catch (e) {
    if (n !== asked) return
    flows.value = null
    error.value = e.message
  }
}
every(5000, load)
watch([chosen, () => usage.state, () => JSON.stringify(read())], () => (Object.assign(form, read()), load()))
</script>

<template>
  <section class="section fill">
    <UsageHead :chosen="chosen" @choose="set({ interface: $event })" />
    <form class="flex flex-wrap items-end gap-x-3 gap-y-2 border-b border-line px-3 py-2" @submit.prevent="set(form)">
      <label class="grid">{{ t('Address') }}<input v-model.trim="form.host" class="field w-52" placeholder="192.0.2.10" /></label>
      <label class="grid"
        >{{ t('Application') }}<input v-model.trim="form.application" class="field w-40" placeholder="TLS" maxlength="100"
      /></label>
      <label class="grid"
        >{{ t('Direction')
        }}<select v-model="form.direction" class="field">
          <option value="">{{ t('All') }}</option>
          <option value="out">{{ t('From inside to outside') }}</option>
          <option value="in">{{ t('From outside to inside') }}</option>
          <option value="local">{{ t('Only inside') }}</option>
          <option value="remote">{{ t('Only outside') }}</option>
        </select></label
      >
      <button type="submit" class="btn btn-main">{{ t('Filter') }}</button>
    </form>
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <template v-if="flows">
      <ListTools :list="list">
        <span v-if="flows.total > flows.list.length" class="text-fg-muted">{{
          t('The {n} with most traffic, of {total}', { n: flows.list.length, total: flows.total })
        }}</span>
      </ListTools>
      <div class="scroller"><FlowTable :list="list" :inter="chosen" /></div>
      <p v-if="!list.found.value.length" class="p-3 text-fg-muted">{{ t('Nothing found.') }}</p>
    </template>
  </section>
</template>
