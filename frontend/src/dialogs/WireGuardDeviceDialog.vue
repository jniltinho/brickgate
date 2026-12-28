<script setup>
// Adds a device of WireGuard, or gives it another file. The file is shown once, in the same dialog.
import { computed, onMounted, reactive, ref, useId, useTemplateRef } from 'vue'
import { FileDown, Smartphone } from 'lucide-vue-next'
import { encode } from 'uqr'
import { api, download } from '../api'
import { t } from '../i18n'
import BusyIcon from '../components/BusyIcon.vue'
import FormField from '../components/FormField.vue'
import BaseDialog from './BaseDialog.vue'

const props = defineProps({ device: Object })
const emit = defineEmits(['close', 'saved'])
const old = props.device.id
const accounts = ref([])
const fields = computed(() => [
  { key: 'account_id', label: 'User', type: 'select', options: accounts.value.map((a) => [a.id, a.username]) },
  { key: 'name', label: 'Name', type: 'text', example: 'Telephone' },
])
const data = reactive({ account_id: null, name: '' })
const uid = useId() + '-'
const issues = ref([])
const error = ref('')
const busy = ref(false)
const file = ref(null)
const code = ref(null) // { size, path }
const dialog = useTemplateRef('dialog')

onMounted(async () => {
  if (old) return
  try {
    accounts.value = (await api('GET', '/accounts')).filter((a) => a.vpn)
    data.account_id = accounts.value[0]?.id ?? null
  } catch (e) {
    error.value = e.message
  }
})
async function make() {
  busy.value = true
  issues.value = []
  error.value = ''
  try {
    file.value = await api('POST', old ? `/wireguard/devices/${old}/file` : '/wireguard/devices', old ? undefined : { ...data })
    emit('saved')
    try {
      const { size, data: dots } = encode(file.value.text, { ecc: 'L', border: 4 })
      const path = dots.flatMap((line, y) => line.map((dark, x) => (dark ? `M${x} ${y}h1v1h-1z` : ''))).join('')
      code.value = { size, path }
    } catch {
      // too many networks for a code: the file is left
    }
  } catch (e) {
    issues.value = e.issues || []
    if (!issues.value.length || old) error.value = issues.value.map((i) => i.message).join('; ') || e.message
  } finally {
    busy.value = false
  }
}
const save = () => download(new Blob([file.value.text]), file.value.name)
</script>

<template>
  <BaseDialog
    ref="dialog"
    :title="old ? t('New file for {name}', { name: device.name }) : t('New device')"
    size="w-[36rem]"
    :dirty="() => !file && !!data.name"
    @close="emit('close')"
  >
    <template #icon><Smartphone class="size-5" aria-hidden="true" /></template>
    <template v-if="file">
      <div class="space-y-3 p-(--pad)">
        <template v-if="code">
          <p>{{ t('Read the code with the WireGuard application of the telephone, or download the file for a computer.') }}</p>
          <svg
            :viewBox="`0 0 ${code.size} ${code.size}`"
            class="mx-auto size-80 bg-white"
            role="img"
            :aria-label="t('Code for the telephone')"
            shape-rendering="crispEdges"
          >
            <path :d="code.path" fill="#000" />
          </svg>
        </template>
        <p v-else>{{ t('The file is too long for a code: download it and take it to the device.') }}</p>
        <p class="text-warn">
          {{ t('It is shown only now: the firewall keeps no copy. Who has it is in, so delete the file after use.') }}
        </p>
      </div>
      <footer class="dialog-foot">
        <button type="button" class="btn btn-main btn-icon" @click="save">
          <FileDown class="size-4" aria-hidden="true" />{{ t('Download') }}
        </button>
        <button type="button" class="btn" @click="dialog.close()">{{ t('Close') }}</button>
      </footer>
    </template>
    <form v-else class="flex min-h-0 flex-1 flex-col" novalidate autocomplete="off" @submit.prevent="make">
      <div v-if="old" class="space-y-3 p-(--pad)">
        <p>{{ t('The device gets a new key. The file it has now stops working at once.') }}</p>
        <p v-if="error" class="text-err" role="alert">{{ error }}</p>
      </div>
      <div v-else class="form grid grid-cols-[10rem_minmax(0,1fr)] gap-x-4 gap-y-3.5 p-(--pad)">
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
        <button type="submit" class="btn btn-main btn-icon" :disabled="busy"><BusyIcon :busy="busy" />{{ t('Make the file') }}</button>
      </footer>
    </form>
  </BaseDialog>
</template>
