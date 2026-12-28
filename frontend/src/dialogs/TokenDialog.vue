<script setup>
// Makes or edits a token of the API. The secret of a new one is shown once, in the same dialog.
import { reactive, ref, useId, useTemplateRef } from 'vue'
import { Copy, KeyRound } from 'lucide-vue-next'
import { api, session } from '../api'
import { t } from '../i18n'
import { toast, toastError } from '../toast'
import BusyIcon from '../components/BusyIcon.vue'
import FormField from '../components/FormField.vue'
import BaseDialog from './BaseDialog.vue'

const props = defineProps({ token: Object, accounts: Array })
const emit = defineEmits(['close', 'saved'])
const x = props.token
const editing = !!x.id
const fields = [
  { key: 'name', label: 'Name', type: 'text', hint: 'Of the program that will use it' },
  {
    key: 'account_id',
    label: 'Account',
    type: 'select',
    options: props.accounts.map((a) => [a.id, a.username]),
    hint: 'The token never may more than its account, and ends with it',
  },
  {
    key: 'change',
    label: 'May',
    type: 'select',
    options: [
      [false, 'Read'],
      [true, 'Read and change'],
    ],
  },
  {
    key: 'networks',
    label: 'Only from',
    type: 'list',
    example: '192.0.2.10, 2001:db8::/64',
    hint: 'Empty: from wherever the console is reached',
  },
  { key: 'until', label: 'Last day', type: 'date', hint: 'Empty: without an end' },
  { key: 'enabled', label: 'Token on', type: 'checkbox' },
]
const year = new Date()
year.setFullYear(year.getFullYear() + 1)
const data = reactive({
  name: x.name || '',
  account_id: x.account_id || session.account.id,
  change: !!x.change,
  networks: x.networks?.split(' ').filter(Boolean) || [],
  until: editing ? x.until : year.toISOString().slice(0, 10),
  enabled: editing ? x.enabled : true,
})
let before = JSON.stringify(data)
const dirty = () => JSON.stringify(data) !== before
const uid = useId() + '-'
const issues = ref([])
const error = ref('')
const busy = ref(false)
const secret = ref('')
const dialog = useTemplateRef('dialog')

async function save() {
  busy.value = true
  issues.value = []
  error.value = ''
  try {
    const made = await api(editing ? 'PUT' : 'POST', '/tokens' + (editing ? `/${x.id}` : ''), { ...data })
    emit('saved')
    before = JSON.stringify(data)
    toast(t('{name} was saved', { name: data.name }))
    if (editing) dialog.value.close()
    else secret.value = made.secret
  } catch (e) {
    issues.value = e.issues || []
    if (!issues.value.length) error.value = e.message
  } finally {
    busy.value = false
  }
}
async function copy() {
  try {
    await navigator.clipboard.writeText(secret.value)
    toast(t('The token was copied'))
  } catch {
    toastError(new Error(t('The browser did not let it be copied: select it and copy it by hand')))
  }
}
</script>

<template>
  <BaseDialog
    ref="dialog"
    :title="editing ? t('Edit {name}', { name: x.name }) : t('New API token')"
    size="w-[44rem]"
    :dirty="dirty"
    @close="emit('close')"
  >
    <template #icon><KeyRound class="size-5" aria-hidden="true" /></template>
    <template v-if="secret">
      <div class="space-y-3 p-(--pad)">
        <label :for="uid + 'secret'" class="block font-semibold">{{ t('The token of {name}', { name: data.name }) }}</label>
        <div class="flex gap-2">
          <input :id="uid + 'secret'" :value="secret" readonly class="field w-full font-mono" @focus="$event.target.select()" />
          <button type="button" class="btn btn-icon flex-none" @click="copy"><Copy class="size-4" />{{ t('Copy') }}</button>
        </div>
        <p>{{ t('It is shown only now: the firewall keeps no copy. Who has it uses the firewall as this account.') }}</p>
      </div>
      <footer class="dialog-foot">
        <button type="button" class="btn btn-main" @click="dialog.close()">{{ t('Close') }}</button>
      </footer>
    </template>
    <form v-else class="flex min-h-0 flex-1 flex-col" novalidate autocomplete="off" @submit.prevent="save">
      <div class="form grid grid-cols-[10rem_minmax(0,1fr)] gap-x-4 gap-y-3.5 p-(--pad)">
        <template v-for="f in fields" :key="f.key">
          <label :for="uid + f.key" class="lbl">{{ t(f.label) }}</label>
          <FormField
            v-model="data[f.key]"
            :field="f"
            :form="data"
            :input-id="uid + f.key"
            :issue="issues.find((i) => i.field === f.key)?.message"
          />
        </template>
        <p v-if="error" class="col-span-2 text-err" role="alert">{{ error }}</p>
      </div>
      <footer class="dialog-foot">
        <button type="button" class="btn" @click="dialog.leave()">{{ t('Cancel') }}</button>
        <button type="submit" class="btn btn-main btn-icon" :disabled="busy"><BusyIcon :busy="busy" />{{ t('Save') }}</button>
      </footer>
    </form>
  </BaseDialog>
</template>
