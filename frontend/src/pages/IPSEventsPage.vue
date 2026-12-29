<script setup>
// What was recognised, newest first; and from a line the way to an exception, or to another action of its rule.
import { onMounted, reactive, ref } from 'vue'
import { Pencil, Plus } from 'lucide-vue-next'
import { api, canChange } from '../api'
import { t, when } from '../i18n'
import { exceptionOf, flowOf, groups, outcomes } from '../ips'
import { number } from '../links'
import IPSRuleDialog from '../dialogs/IPSRuleDialog.vue'
import ActionsMenu from '../components/ActionsMenu.vue'
import LoadingState from '../components/LoadingState.vue'
import RuleFromFlow from '../components/RuleFromFlow.vue'

const PAGE = 500 // that the server gives
const form = reactive({ search: '', group: '', outcome: '' })
const list = ref([])
const more = ref(false)
const busy = ref(false)
const done = ref(false)
const error = ref('')
let asked = ''
async function search(on) {
  busy.value = true
  error.value = ''
  try {
    if (!on) asked = new URLSearchParams(Object.entries(form).filter(([, v]) => v)).toString()
    const page = await api('GET', `/ips/events?${asked}${on ? '&before=' + list.value.at(-1).id : ''}`)
    list.value = on ? [...list.value, ...page] : page
    more.value = page.length === PAGE
    done.value = true
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
onMounted(() => search(false))

const except = ref(null)
const changing = ref(null)
const actions = (e) =>
  canChange()
    ? [
        { label: t('New exception from this event…'), icon: Plus, run: () => (except.value = e) },
        { label: t('Change this rule…'), icon: Pencil, run: () => (changing.value = e) },
      ]
    : []
const end = (address, port) => (port ? (address.includes(':') ? `[${address}]:${port}` : `${address}:${port}`) : address)
const colour = { blocked: 'text-ok', warned: 'text-warn', missed: 'text-err' }
</script>

<template>
  <section class="section fill">
    <form class="flex flex-wrap items-end gap-x-3 gap-y-2 border-b border-line px-3 py-2" @submit.prevent="search(false)">
      <label class="grid"
        >{{ t('Rule, message or address') }}<input v-model="form.search" type="search" class="field w-72" maxlength="200"
      /></label>
      <label class="grid"
        >{{ t('Group')
        }}<select v-model="form.group" class="field">
          <option value="">{{ t('All') }}</option>
          <option v-for="(g, key) in groups" :key="key" :value="key">{{ t(g[0]) }}</option>
        </select></label
      >
      <label class="grid"
        >{{ t('Result')
        }}<select v-model="form.outcome" class="field">
          <option value="">{{ t('All') }}</option>
          <option v-for="(label, key) in outcomes" :key="key" :value="key">{{ t(label) }}</option>
        </select></label
      >
      <button type="submit" class="btn btn-main" :disabled="busy">{{ t('Search') }}</button>
    </form>
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <LoadingState v-if="busy && !done" />
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <th class="w-28">{{ t('Actions') }}</th>
            <th>{{ t('Date') }}</th>
            <th>{{ t('Result') }}</th>
            <th>{{ t('Rule') }}</th>
            <th>{{ t('Group') }}</th>
            <th>{{ t('Source') }}</th>
            <th>{{ t('Destination') }}</th>
            <th class="!text-right">{{ t('Times') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="e in list" :key="e.id">
            <td><ActionsMenu :of="String(e.sid)" :actions="actions(e)" /></td>
            <td class="whitespace-nowrap">{{ when(e.at) }}</td>
            <td class="font-semibold whitespace-nowrap" :class="colour[e.outcome]">{{ t(outcomes[e.outcome] || e.outcome) }}</td>
            <td class="wrap-anywhere">
              <b>{{ e.message }}</b>
              <div class="text-fg-muted">{{ e.sid }}<template v-if="e.class">, {{ e.class }}</template></div>
            </td>
            <td>{{ t(groups[e.group]?.[0] || e.group) }}</td>
            <td>{{ end(e.source, e.source_port) }}</td>
            <td>
              {{ end(e.destination, e.destination_port) }}
              <span class="text-fg-muted">{{ e.protocol.toUpperCase() }}</span>
            </td>
            <td class="text-right tabular-nums">{{ number(e.count) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="done && !list.length && !busy" class="p-3 text-fg-muted">{{ t('Nothing found.') }}</p>
    <p v-if="more" class="p-2">
      <button type="button" class="linkbtn" :disabled="busy" @click="search(true)">{{ t('Search further back') }}</button>
    </p>
    <RuleFromFlow v-if="except" :flow="flowOf(except)" :make="exceptionOf" @close="except = null" />
    <IPSRuleDialog v-if="changing" :sid="changing.sid" @close="changing = null" />
  </section>
</template>
