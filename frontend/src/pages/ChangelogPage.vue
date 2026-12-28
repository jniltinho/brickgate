<script setup>
import { onMounted, ref } from 'vue'
import { api, canChange, config, loadConfig } from '../api'
import { t, when } from '../i18n'
import { kinds } from '../kinds'
import { toast } from '../toast'
import ConfirmDialog from '../dialogs/ConfirmDialog.vue'

const list = ref([])
const loaded = ref(false)
const more = ref(false)
const error = ref('')
const asking = ref(0)
const ops = { add: 'Created', change: 'Changed', delete: 'Deleted', reorder: 'Reordered' }
const states = { active: 'In use', pending: 'Waiting', undone: 'Undone' }

async function load(before = 0) {
  try {
    const page = await api('GET', `/revisions?before=${before}`)
    list.value = before ? [...list.value, ...page] : page
    more.value = page.length === 50
  } catch (e) {
    error.value = e.message
  }
  loaded.value = true
}
onMounted(load)

async function restore() {
  await api('POST', `/revisions/${asking.value}/restore`)
  await Promise.all([loadConfig(), load()])
  toast(t('The configuration of revision {n} is in use again', { n: asking.value }))
}
const state = (r) => (r.state === 'active' && r.number !== config.revision.number ? '' : t(states[r.state]))
</script>

<template>
  <section class="section fill">
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <p v-if="!loaded" class="loading">{{ t('Loading…') }}</p>
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <th>{{ t('Revision') }}</th>
            <th>{{ t('Date') }}</th>
            <th>{{ t('Author') }}</th>
            <th>{{ t('Source') }}</th>
            <th>{{ t('Changes') }}</th>
            <th>{{ t('State') }}</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in list" :key="r.number">
            <td>{{ r.number }}</td>
            <td class="whitespace-nowrap">{{ when(r.at) }}</td>
            <td>{{ r.author }}</td>
            <td>{{ t(r.source) }}</td>
            <td>
              <div v-for="(c, i) in r.changes.slice(0, 5)" :key="i">
                {{ t(ops[c.op]) }}: {{ c.name || t(kinds[c.kind]?.label || c.kind) }}
              </div>
              <div v-if="r.changes.length > 5" class="text-fg-muted">{{ t('and {n} more', { n: r.changes.length - 5 }) }}</div>
            </td>
            <td>{{ state(r) }}</td>
            <td class="space-x-3 text-right whitespace-nowrap">
              <template v-if="canChange() && r.number !== config.revision.number && r.state === 'active'">
                <button type="button" class="linkbtn" @click="asking = r.number">{{ t('Return to this revision') }}</button>
              </template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="more" class="p-2">
      <button type="button" class="linkbtn" @click="load(list.at(-1).number)">{{ t('Show more') }}</button>
    </p>
    <ConfirmDialog
      v-if="asking"
      :title="t('Return to revision {n}?', { n: asking })"
      :confirm="t('Return to this revision')"
      :action="restore"
      @close="asking = 0"
    >
      <p>{{ t('Everything changed after it is replaced. The changelog keeps it, so this can be undone too.') }}</p>
    </ConfirmDialog>
  </section>
</template>
