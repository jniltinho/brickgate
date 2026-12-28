<script setup>
// Opens a backup, shows what a restore would change, asks for the cards that are missing, and restores.
import { onMounted, reactive, ref, useTemplateRef } from 'vue'
import { TriangleAlert } from 'lucide-vue-next'
import { api } from '../api'
import { t, when } from '../i18n'
import { kinds } from '../kinds'
import BaseDialog from './BaseDialog.vue'

const props = defineProps({ backup: Object }) // a stored one; without it a file is asked
const emit = defineEmits(['close'])
const dialog = useTemplateRef('dialog')
const file = ref('')
const passphrase = ref('')
const plan = ref(null)
const missing = ref([])
const cards = reactive({})
const devices = ref([])
const problems = ref([])
const busy = ref(false)
const ops = { add: 'Created', change: 'Changed', delete: 'Deleted', reorder: 'Reordered' }

function read(e) {
  const f = e.target.files[0]
  file.value = ''
  if (!f) return
  const r = new FileReader()
  r.onload = () => (file.value = r.result.split(',')[1])
  r.readAsDataURL(f)
}
async function send(apply) {
  busy.value = true
  problems.value = []
  try {
    const from = props.backup ? { id: props.backup.id } : { file: file.value, passphrase: passphrase.value }
    const out = await api('POST', '/restore', { ...from, cards, apply })
    if (apply) return location.assign('/') // everybody is signed out, and the certificate may be another
    plan.value = out.plan
    if (out.plan.missing.length) {
      missing.value = out.plan.missing
      devices.value = (await api('GET', '/links')).filter((l) => l.mac && !l.card)
    }
  } catch (e) {
    problems.value = e.issues?.length ? e.issues.map((i) => (i.name ? `${i.name}: ${i.message}` : i.message)) : [e.message]
  } finally {
    busy.value = false
  }
}
onMounted(() => props.backup && send(false))
</script>

<template>
  <BaseDialog
    ref="dialog"
    :title="backup ? t('Restore the backup of {date}', { date: when(backup.at) }) : t('Restore from a file')"
    size="w-[46rem]"
    @close="emit('close')"
  >
    <form v-if="!backup && !plan" class="grid grid-cols-[10rem_1fr] items-center gap-2 p-4" @submit.prevent="send(false)">
      <label for="restore-file">{{ t('File') }}</label>
      <input id="restore-file" type="file" @change="read" />
      <label for="restore-phrase">{{ t('Passphrase') }}</label>
      <input id="restore-phrase" v-model="passphrase" type="password" class="field" autocomplete="off" />
      <button type="submit" class="hidden" />
    </form>
    <div v-if="plan" class="max-h-[60vh] space-y-3 overflow-auto p-4">
      <p>
        {{ t('Made by {author} on {date}, with version {version}.', { author: plan.author, date: when(plan.at), version: plan.version }) }}
        {{ plan.comment }}
      </p>
      <section>
        <h3 class="font-semibold">{{ t('Changes in the configuration') }}</h3>
        <p v-if="!plan.changes.length">{{ t('None') }}</p>
        <ul class="max-h-48 overflow-auto">
          <li v-for="(c, i) in plan.changes" :key="i">{{ t(ops[c.op]) }}: {{ c.name || t(kinds[c.kind]?.label || c.kind) }}</li>
        </ul>
      </section>
      <section v-if="missing.length">
        <h3 class="font-semibold">{{ t('Network cards that this machine does not have') }}</h3>
        <div v-for="m in missing" :key="m" class="mt-1 grid grid-cols-[10rem_1fr] items-center">
          <label :for="'card-' + m">{{ m }}</label>
          <select :id="'card-' + m" v-model="cards[m]" class="field">
            <option v-for="l in devices" :key="l.name" :value="l.name">{{ l.name }} ({{ l.mac }})</option>
            <option :value="m">{{ t('{name}: the interface waits for that card', { name: m }) }}</option>
            <option value="-">{{ t('None: the interface is switched off') }}</option>
          </select>
        </div>
      </section>
      <ul class="space-y-1 rounded-(--radius) border border-warn bg-warn-soft px-3 py-2">
        <li class="flex gap-2">
          <TriangleAlert class="mt-0.5 size-4 flex-none" />{{
            t('Everybody is signed out. Sign in with an account of the backup ({names}) and its password of then, and keep the change.', {
              names: plan.accounts.join(', '),
            })
          }}
        </li>
        <li class="flex gap-2">
          <TriangleAlert class="mt-0.5 size-4 flex-none" />{{
            t('Without that, configuration, accounts and certificate return to what they are now after three minutes.')
          }}
        </li>
        <li v-if="!plan.same_certificate" class="flex gap-2">
          <TriangleAlert class="mt-0.5 size-4 flex-none" />{{ t('The certificate of the console changes: the browser may ask about it.') }}
        </li>
        <li v-if="!plan.new_files" class="flex gap-2">
          <TriangleAlert class="mt-0.5 size-4 flex-none" />{{
            t('Passwords and VPN client files of the backup are valid again, also those changed or revoked since.')
          }}
        </li>
        <li v-if="plan.new_files" class="flex gap-2">
          <TriangleAlert class="mt-0.5 size-4 flex-none" />{{
            t('The backup is of another VPN authority: every VPN user needs a new client file.')
          }}
        </li>
      </ul>
    </div>
    <div v-if="problems.length" class="px-4 pb-3 text-err" role="alert">
      <p v-for="p in problems.slice(0, 8)" :key="p">{{ p }}</p>
    </div>
    <footer class="dialog-foot">
      <button v-if="plan" type="button" class="btn btn-danger" :disabled="busy || missing.some((m) => !cards[m])" @click="send(true)">
        {{ t('Restore') }}
      </button>
      <button v-else-if="!backup" type="button" class="btn btn-main" :disabled="busy || !file" @click="send(false)">
        {{ t('Open the file') }}
      </button>
      <button type="button" class="btn" data-first @click="dialog.close()">{{ t('Cancel') }}</button>
    </footer>
  </BaseDialog>
</template>
