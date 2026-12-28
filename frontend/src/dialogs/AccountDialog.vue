<script setup>
// Creates or edits an account of the console, of the VPN or of both.
import { reactive, ref, useId, useTemplateRef } from 'vue'
import { UserRound } from 'lucide-vue-next'
import { api, loadConfig } from '../api'
import { t } from '../i18n'
import { toast } from '../toast'
import BusyIcon from '../components/BusyIcon.vue'
import FormField from '../components/FormField.vue'
import BaseDialog from './BaseDialog.vue'

const props = defineProps({ account: Object })
const emit = defineEmits(['close', 'saved'])
const editing = !!props.account.id
const fields = [
  { key: 'username', label: 'User name', type: 'text', hint: 'Lower-case letters, digits, dot, dash and underscore' },
  { key: 'full_name', label: 'Full name', type: 'text' },
  {
    key: 'password',
    label: 'Password',
    type: 'password',
    generate: true,
    hint: editing ? 'Empty: the password stays' : 'At least 10 characters',
  },
  {
    key: 'role',
    label: 'Access to the console',
    type: 'select',
    options: [
      ['none', 'No access'],
      ['auditor', 'Auditor: sees everything, changes nothing'],
      ['admin', 'Administrator'],
    ],
  },
  { key: 'vpn', label: 'Access to the VPN', type: 'checkbox', hint: 'With a client file, and a profile that gives it networks' },
  { key: 'enabled', label: 'Account on', type: 'checkbox', hint: 'Without it: no sign-in, and its VPN connection ends' },
]
const a = props.account
const data = reactive({
  username: a.username || '',
  full_name: a.full_name || '',
  password: '',
  role: a.role || 'none',
  vpn: editing ? a.vpn : true,
  enabled: editing ? a.enabled : true,
})
const before = JSON.stringify(data)
const dirty = () => JSON.stringify(data) !== before
const uid = useId() + '-'
const issues = ref([])
const error = ref('')
const busy = ref(false)
const dialog = useTemplateRef('dialog')

async function save() {
  busy.value = true
  issues.value = []
  error.value = ''
  try {
    await api(editing ? 'PUT' : 'POST', '/accounts' + (editing ? `/${a.id}` : ''), { ...data })
    await loadConfig() // the definition of the account has its name
    emit('saved')
    toast(t('{name} was saved', { name: data.username }))
    dialog.value.close()
  } catch (e) {
    issues.value = e.issues || []
    if (!issues.value.length) error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog
    ref="dialog"
    :title="editing ? t('Edit {name}', { name: a.username }) : t('New user')"
    size="w-[44rem]"
    :dirty="dirty"
    @close="emit('close')"
  >
    <template #icon><UserRound class="size-5" aria-hidden="true" /></template>
    <form class="flex min-h-0 flex-1 flex-col" novalidate autocomplete="off" @submit.prevent="save">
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
        <div class="col-span-2" role="alert">
          <p v-if="error" class="text-err">{{ error }}</p>
          <p v-for="i in issues.filter((x) => !fields.some((f) => f.key === x.field))" :key="i.object + i.field" class="text-err">
            <b v-if="i.name">{{ i.name }}: </b>{{ i.message }}
          </p>
        </div>
      </div>
      <footer class="dialog-foot">
        <button type="button" class="btn" @click="dialog.leave()">{{ t('Cancel') }}</button>
        <button type="submit" class="btn btn-main btn-icon" :disabled="busy"><BusyIcon :busy="busy" />{{ t('Save') }}</button>
      </footer>
    </form>
  </BaseDialog>
</template>
