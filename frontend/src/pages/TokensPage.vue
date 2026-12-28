<script setup>
// The tokens with which programs use the API.
import { computed, onMounted, ref } from 'vue'
import { FileDown, Pencil, Plus, Trash2 } from 'lucide-vue-next'
import { api, canChange } from '../api'
import { t, when } from '../i18n'
import { useList } from '../list'
import { useObjects } from '../objects'
import { toast, toastError } from '../toast'
import ActionsMenu from '../components/ActionsMenu.vue'
import ListTools from '../components/ListTools.vue'
import LoadingState from '../components/LoadingState.vue'
import SortHead from '../components/SortHead.vue'
import ToggleSwitch from '../components/ToggleSwitch.vue'
import ConfirmDialog from '../dialogs/ConfirmDialog.vue'
import TokenDialog from '../dialogs/TokenDialog.vue'

const tokens = ref(null)
const accounts = ref([])
const error = ref('')
const busy = ref(false)
const deleting = ref(null)

async function load() {
  try {
    ;[tokens.value, accounts.value] = await Promise.all([api('GET', '/tokens'), api('GET', '/accounts')])
    error.value = ''
  } catch (e) {
    error.value = e.message
  }
}
onMounted(load)
const user = (x) => accounts.value.find((a) => a.id === x.account_id)?.username || '?'
const rows = computed(() =>
  (tokens.value || []).map((x) => ({
    id: x.id,
    x,
    text: `${x.name} ${user(x)} ${x.networks}`.toLowerCase(),
    sort: { name: x.name, account: user(x), until: x.until || '9', used: x.used_at },
  })),
)
const list = useList(rows)
const { editing, edit } = useObjects(list)
const actions = (x) =>
  !canChange()
    ? []
    : [
        { label: t('Edit'), icon: Pencil, run: () => edit(x) },
        { label: t('Delete'), icon: Trash2, danger: true, run: () => (deleting.value = x) },
      ]

async function toggle(x) {
  busy.value = true
  try {
    const { name, account_id, change, networks, until } = x
    await api('PUT', `/tokens/${x.id}`, {
      name,
      account_id,
      change,
      networks: networks.split(' ').filter(Boolean),
      until,
      enabled: !x.enabled,
    })
    await load()
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}
async function remove() {
  await api('DELETE', `/tokens/${deleting.value.id}`)
  toast(t('{name} was deleted', { name: deleting.value.name }))
  load()
}
</script>

<template>
  <section class="section fill">
    <ListTools :list="list">
      <button v-if="canChange()" type="button" class="btn btn-icon" @click="edit({})">
        <Plus class="tone-add size-4" />{{ t('New API token') }}…
      </button>
      <a class="btn btn-icon" href="/api/openapi.yaml" download="go-astaro-openapi.yaml">
        <FileDown class="size-4" />{{ t('Description of the API') }}
      </a>
    </ListTools>
    <p class="px-3 pb-2 text-fg-muted">
      {{
        t('A program sends its token in the header Authorization: Bearer. No token gets to users, keys, certificates, backups or captures.')
      }}
    </p>
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <LoadingState v-if="!tokens && !error" />
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <th class="w-28">{{ t('Actions') }}</th>
            <th class="w-16">{{ t('On') }}</th>
            <SortHead :list="list" by="name">{{ t('Name') }}</SortHead>
            <SortHead :list="list" by="account">{{ t('Account') }}</SortHead>
            <th>{{ t('May') }}</th>
            <th>{{ t('Only from') }}</th>
            <SortHead :list="list" by="until">{{ t('Last day') }}</SortHead>
            <SortHead :list="list" by="used">{{ t('Last use') }}</SortHead>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ x } in list.shown.value" :key="x.id" :class="{ 'row-off': !x.enabled }">
            <td><ActionsMenu :of="x.name" :actions="actions(x)" /></td>
            <td>
              <ToggleSwitch
                :on="x.enabled"
                :disabled="busy || !canChange()"
                :label="x.enabled ? t('Turn off {name}', { name: x.name }) : t('Turn on {name}', { name: x.name })"
                @click="toggle(x)"
              />
            </td>
            <td class="font-semibold">{{ x.name }}</td>
            <td>{{ user(x) }}</td>
            <td>{{ x.change ? t('Read and change') : t('Read') }}</td>
            <td>{{ x.networks.replaceAll(' ', ', ') || t('Anywhere') }}</td>
            <td>{{ x.until || t('Without an end') }}</td>
            <td>{{ x.used_at ? `${when(x.used_at)}, ${x.used_from}` : t('Never') }}</td>
          </tr>
          <tr v-if="tokens && !tokens.length">
            <td colspan="8" class="text-fg-muted">{{ t('No program uses the API.') }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <TokenDialog
      v-if="editing"
      :token="editing"
      :accounts="accounts.filter((a) => a.role !== 'none' || a.id === editing.account_id)"
      @saved="load"
      @close="editing = null"
    />
    <ConfirmDialog
      v-if="deleting"
      :title="t('Delete {name}', { name: deleting.name })"
      :confirm="t('Delete')"
      danger
      :action="remove"
      @close="deleting = null"
    >
      <p>{{ t('The program that uses it is refused from now on.') }}</p>
    </ConfirmDialog>
  </section>
</template>
