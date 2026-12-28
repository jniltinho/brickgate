<script setup>
// The copies of the firewall: the ones made here, the daily ones, and files of them.
import { computed, onMounted, ref } from 'vue'
import { Download, History, Trash2 } from 'lucide-vue-next'
import { api, canChange } from '../api'
import { t, when } from '../i18n'
import { useList } from '../list'
import { toast } from '../toast'
import LoadingState from '../components/LoadingState.vue'
import ListTools from '../components/ListTools.vue'
import SortHead from '../components/SortHead.vue'
import ActionsMenu from '../components/ActionsMenu.vue'
import BackupFileDialog from '../dialogs/BackupFileDialog.vue'
import ConfirmDialog from '../dialogs/ConfirmDialog.vue'
import RestoreDialog from '../dialogs/RestoreDialog.vue'

const list = ref([])
const loaded = ref(false)
const pages = useList(
  computed(() =>
    list.value.map((b) => ({ id: b.id, b, sort: b, text: `${b.author} ${b.comment} ${b.version} ${when(b.at)}`.toLowerCase() })),
  ),
)
const error = ref('')
const comment = ref('')
const asking = ref(null) // { kind: 'new' | 'file' | 'delete' | 'restore', backup }

async function load() {
  try {
    list.value = await api('GET', '/backups')
    error.value = ''
  } catch (e) {
    error.value = e.message
  }
  loaded.value = true
}
onMounted(load)
const ask = (kind, backup) => (asking.value = { kind, backup })
const actions = (b) =>
  !canChange()
    ? []
    : [
        { label: t('Download'), icon: Download, run: () => ask('file', b) },
        { label: t('Restore'), icon: History, run: () => ask('restore', b) },
        { label: t('Delete'), icon: Trash2, danger: true, run: () => ask('delete', b) },
      ]
async function create() {
  await api('POST', '/backups', { comment: comment.value })
  comment.value = ''
  toast(t('The backup was made'))
  load()
}
async function remove() {
  await api('DELETE', `/backups/${asking.value.backup.id}`)
  toast(t('The backup was deleted'))
  load()
}
</script>

<template>
  <section class="section fill">
    <ListTools :list="pages">
      <template v-if="canChange()">
        <button type="button" class="btn btn-main" @click="ask('new')">{{ t('New backup') }}…</button>
        <button type="button" class="btn" @click="ask('restore')">{{ t('Restore from a file') }}…</button>
      </template>
    </ListTools>
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <LoadingState v-if="!loaded" />
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <th class="w-28">{{ t('Actions') }}</th>
            <SortHead :list="pages" by="at">{{ t('Date') }}</SortHead>
            <SortHead :list="pages" by="author">{{ t('Author') }}</SortHead>
            <SortHead :list="pages" by="comment">{{ t('Comment') }}</SortHead>
            <SortHead :list="pages" by="version">{{ t('Version') }}</SortHead>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ b } in pages.shown.value" :key="b.id">
            <td><ActionsMenu :of="when(b.at)" :actions="actions(b)" /></td>
            <td class="font-semibold whitespace-nowrap">{{ when(b.at) }}</td>
            <td>{{ b.author }}</td>
            <td>{{ b.auto ? t('Automatic, daily') : b.comment }}</td>
            <td>{{ b.version }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="space-y-1 p-3 text-fg-muted">
      <p>{{ t('A backup has the configuration, the accounts and the certificate of the console. The last 14 daily ones are kept.') }}</p>
      <p>
        {{
          t('It has no key of the VPN. For a complete one, which keeps the delivered client files working on a new machine, run as root:')
        }}
        <code class="text-fg">brickgate backup FILE</code>
      </p>
    </div>
    <ConfirmDialog
      v-if="asking?.kind === 'new'"
      :title="t('New backup')"
      :confirm="t('Make the backup')"
      :action="create"
      @close="asking = null"
    >
      <form class="grid grid-cols-[8rem_1fr] items-center" @submit.prevent>
        <label for="backup-comment">{{ t('Comment') }}</label>
        <input id="backup-comment" v-model="comment" class="field" maxlength="100" />
      </form>
    </ConfirmDialog>
    <ConfirmDialog
      v-if="asking?.kind === 'delete'"
      :title="t('Delete the backup of {date}?', { date: when(asking.backup.at) })"
      :confirm="t('Delete')"
      danger
      :action="remove"
      @close="asking = null"
    >
      <p>{{ t('It cannot be brought back. Files that were downloaded stay.') }}</p>
    </ConfirmDialog>
    <BackupFileDialog v-if="asking?.kind === 'file'" :backup="asking.backup" @close="asking = null" />
    <RestoreDialog v-if="asking?.kind === 'restore'" :backup="asking.backup" @close="asking = null" />
  </section>
</template>
