<script setup>
// Search in the stored firewall log, page by page from the newest.
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api, config } from '../api'
import { t } from '../i18n'
import { labelOf } from '../kinds'
import { useList } from '../list'
import { special } from '../log'
import ListTools from '../components/ListTools.vue'
import LoadingState from '../components/LoadingState.vue'
import LogTable from '../components/LogTable.vue'

const local = (d) => new Date(d - d.getTimezoneOffset() * 60e3).toISOString().slice(0, 16)
const form = reactive({ from: local(new Date(Date.now() - 24 * 3600e3)), to: '', address: '', port: '', action: '', rule: '', text: '' })
// a link from another page brings what to search
const query = useRoute().query
for (const k of ['address', 'port', 'action', 'rule', 'text']) form[k] = query[k] || ''
const list = ref([])
const pages = useList(
  computed(() => list.value.map((e) => ({ id: e.key, e }))),
  { ordered: true },
)
const next = ref('')
const error = ref('')
const busy = ref(false)
const done = ref(false)
let key = 0
let asked = ''
const rules = computed(() => config.objects.filter((o) => o.kind === 'rule' || o.kind === 'nat').map((o) => [o.id, labelOf(o)]))

async function search(more) {
  busy.value = true
  error.value = ''
  try {
    if (!more) {
      const q = Object.entries(form).filter(([, v]) => v !== '' && v != null)
      asked = new URLSearchParams(q.map(([k, v]) => [k, k === 'from' || k === 'to' ? new Date(v).getTime() : v])).toString()
      list.value = []
      pages.state.page = 1
    }
    const page = await api('GET', `/log?${asked}&before=${encodeURIComponent(more ? next.value : '')}`)
    list.value = [...list.value, ...page.entries.map((e) => ({ ...e, key: ++key }))]
    next.value = page.next
    done.value = true
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
onMounted(() => search(false))
</script>

<template>
  <section class="section fill">
    <form class="flex flex-wrap items-end gap-x-3 gap-y-2 border-b border-line px-3 py-2" @submit.prevent="search(false)">
      <label class="grid">{{ t('Since') }}<input v-model="form.from" type="datetime-local" class="field" /></label>
      <label class="grid">{{ t('Until') }}<input v-model="form.to" type="datetime-local" class="field" /></label>
      <label class="grid"
        >{{ t('Address or network') }}<input v-model="form.address" class="field w-52" placeholder="192.0.2.0/24"
      /></label>
      <label class="grid">{{ t('Port') }}<input v-model="form.port" type="number" min="1" max="65535" class="field w-24" /></label>
      <label class="grid"
        >{{ t('Action')
        }}<select v-model="form.action" class="field">
          <option value="">{{ t('All') }}</option>
          <option value="allow">{{ t('Allow') }}</option>
          <option value="drop">{{ t('Drop') }}</option>
          <option value="reject">{{ t('Reject') }}</option>
          <option value="nat">{{ t('NAT') }}</option>
        </select></label
      >
      <label class="grid"
        >{{ t('Rule')
        }}<select v-model="form.rule" class="field max-w-64">
          <option value="">{{ t('All') }}</option>
          <option v-for="(label, id) in special" :key="id" :value="id">{{ t(label) }}</option>
          <option v-for="[id, label] in rules" :key="id" :value="id">{{ label }}</option>
        </select></label
      >
      <label class="grid">{{ t('Text') }}<input v-model="form.text" class="field w-52" placeholder="tcp -443" /></label>
      <button type="submit" class="btn btn-main" :disabled="busy">{{ t('Search') }}</button>
    </form>
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <ListTools v-if="list.length" :list="pages" searched />
    <LoadingState v-if="busy && !list.length" />
    <div class="scroller"><LogTable :entries="pages.shown.value.map((r) => r.e)" /></div>
    <p v-if="done && !list.length && !next && !busy" class="p-3 text-fg-muted">
      {{ t('Nothing found.') }} {{ t('Only what a rule with its log on decided is here, and what a limit dropped.') }}
    </p>
    <p v-if="next" class="p-2">
      <button type="button" class="linkbtn" :disabled="busy" @click="search(true)">{{ t('Search further back') }}</button>
    </p>
  </section>
</template>
