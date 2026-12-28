<script setup>
// The people: who signs in to the console, who connects to the VPN, and their client files.
import { computed, onMounted, ref } from 'vue'
import { FileDown, FileX, Pencil, Plus, ShieldOff, Trash2, TriangleAlert } from 'lucide-vue-next'
import { api, canChange, config, download, loadConfig, nameOf, session } from '../api'
import { t, when } from '../i18n'
import { useList } from '../list'
import { useObjects } from '../objects'
import { toast } from '../toast'
import LoadingState from '../components/LoadingState.vue'
import ActionsMenu from '../components/ActionsMenu.vue'
import ListTools from '../components/ListTools.vue'
import SortHead from '../components/SortHead.vue'
import AccountDialog from '../dialogs/AccountDialog.vue'
import ConfirmDialog from '../dialogs/ConfirmDialog.vue'

const accounts = ref(null)
const error = ref('')
const asking = ref(null) // { kind: 'issue' | 'revoke' | 'factor' | 'delete', account }
const roles = { admin: 'Administrator', auditor: 'Auditor', none: 'No access' }

async function load() {
  try {
    accounts.value = await api('GET', '/accounts')
    error.value = ''
  } catch (e) {
    error.value = e.message
  }
}
onMounted(load)
const rows = computed(() =>
  (accounts.value || []).map((a) => ({
    id: a.id,
    a,
    text: `${a.username} ${a.full_name}`.toLowerCase(),
    sort: { user: a.username, name: a.full_name, console: t(roles[a.role]), file: a.vpn_expires || 0 },
  })),
)
const list = useList(rows)
const { editing, edit } = useObjects(list)
const profiles = (a) =>
  config.objects.filter((o) => o.kind === 'vpn_profile' && o.data.accounts?.includes(`account:${a.id}`)).map((o) => nameOf(o.id))
const month = 30 * 24 * 3600 * 1000
const actions = (a) =>
  !canChange()
    ? []
    : [
        { label: t('Edit'), icon: Pencil, run: () => edit(a) },
        ...(a.vpn ? [{ label: t('New client file'), icon: FileDown, run: () => (asking.value = { kind: 'issue', account: a }) }] : []),
        ...(a.vpn_expires
          ? [{ label: t('Revoke the client file'), icon: FileX, run: () => (asking.value = { kind: 'revoke', account: a }) }]
          : []),
        ...(a.second_factor && a.id !== session.account.id
          ? [{ label: t('Remove the second factor'), icon: ShieldOff, run: () => (asking.value = { kind: 'factor', account: a }) }]
          : []),
        { label: t('Delete'), icon: Trash2, danger: true, run: () => (asking.value = { kind: 'delete', account: a }) },
      ]

async function act() {
  const { kind, account: a } = asking.value
  if (kind === 'issue') {
    download(await api('POST', `/accounts/${a.id}/vpn-file`), `${a.username}.ovpn`)
    toast(t('The client file of {name} was issued', { name: a.username }))
  } else if (kind === 'revoke') {
    await api('DELETE', `/accounts/${a.id}/vpn-file`)
    toast(t('The client file of {name} was revoked', { name: a.username }))
  } else if (kind === 'factor') {
    await api('DELETE', `/accounts/${a.id}/second-factor`)
    toast(t('The second factor of {name} was removed', { name: a.username }))
  } else {
    await api('DELETE', `/accounts/${a.id}`)
    await loadConfig()
    toast(t('{name} was deleted', { name: a.username }))
  }
  load()
}
</script>

<template>
  <section class="section fill">
    <ListTools :list="list">
      <button v-if="canChange()" type="button" class="btn btn-icon" @click="edit({})">
        <Plus class="tone-add size-4" />{{ t('New user') }}…
      </button>
    </ListTools>
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <LoadingState v-if="!accounts && !error" />
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <th class="w-28">{{ t('Actions') }}</th>
            <SortHead :list="list" by="user">{{ t('User') }}</SortHead>
            <SortHead :list="list" by="name">{{ t('Full name') }}</SortHead>
            <SortHead :list="list" by="console">{{ t('Console') }}</SortHead>
            <th>{{ t('Second factor') }}</th>
            <th>{{ t('VPN') }}</th>
            <SortHead :list="list" by="file">{{ t('Client file valid until') }}</SortHead>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ a } in list.shown.value" :key="a.id" :class="{ 'row-off': !a.enabled }">
            <td><ActionsMenu :of="a.username" :actions="actions(a)" /></td>
            <td class="font-semibold">
              {{ a.username }}<span v-if="!a.enabled" class="font-normal text-fg-muted"> ({{ t('off') }})</span>
            </td>
            <td>{{ a.full_name }}</td>
            <td>{{ t(roles[a.role]) }}</td>
            <td>{{ a.second_factor ? t('On') : t('Off') }}</td>
            <td>
              <template v-if="!a.vpn">{{ t('No access') }}</template>
              <template v-else-if="profiles(a).length">{{ profiles(a).join(', ') }}</template>
              <span v-else class="text-warn">{{ t('No profile: cannot connect yet') }}</span>
            </td>
            <td>
              <template v-if="a.vpn_expires">
                <span :class="{ 'text-warn': a.vpn_expires - Date.now() < month }">
                  <TriangleAlert v-if="a.vpn_expires - Date.now() < month" class="mr-1 inline size-4" />{{ when(a.vpn_expires) }}
                </span>
              </template>
              <span v-else-if="a.vpn" class="text-fg-muted">{{ t('None issued') }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <AccountDialog v-if="editing" :account="editing" @saved="load" @close="editing = null" />
    <ConfirmDialog
      v-if="asking"
      :title="
        {
          issue: t('New client file for {name}', { name: asking.account.username }),
          revoke: t('Revoke the client file of {name}?', { name: asking.account.username }),
          factor: t('Remove the second factor of {name}?', { name: asking.account.username }),
          delete: t('Delete {name}', { name: asking.account.username }),
        }[asking.kind]
      "
      :confirm="{ issue: t('Issue and download'), revoke: t('Revoke'), factor: t('Remove'), delete: t('Delete') }[asking.kind]"
      :danger="asking.kind !== 'issue'"
      :action="act"
      @close="asking = null"
    >
      <template v-if="asking.kind === 'issue'">
        <p>
          {{ t('The file has a private key and is delivered only now: the firewall keeps no copy. Send it to the user by a safe way.') }}
        </p>
        <p v-if="asking.account.vpn_expires">{{ t('The file that this user has stops working at once.') }}</p>
      </template>
      <p v-else-if="asking.kind === 'factor'">
        {{ t('Until it is set up again the password alone is enough. Be sure of who asks for it.') }}
      </p>
      <p v-else>{{ t('An open VPN connection of this user ends.') }}</p>
    </ConfirmDialog>
  </section>
</template>
