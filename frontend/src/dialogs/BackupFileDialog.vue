<script setup>
// Asks for the passphrase of a file, twice: without it the file is worth nothing.
import { ref } from 'vue'
import { api, download } from '../api'
import { t, when } from '../i18n'
import ConfirmDialog from './ConfirmDialog.vue'

const props = defineProps({ backup: Object })
const emit = defineEmits(['close'])
const first = ref('')
const again = ref('')
async function save() {
  if (first.value !== again.value) throw new Error(t('The two passphrases are different'))
  const date = new Date(props.backup.at).toISOString().slice(0, 16).replace(/[-:]/g, '').replace('T', '-')
  download(await api('POST', `/backups/${props.backup.id}/file`, { passphrase: first.value }), `brickgate-${date}.backup`)
}
</script>

<template>
  <ConfirmDialog
    :title="t('Download the backup of {date}', { date: when(backup.at) })"
    :confirm="t('Download')"
    :action="save"
    @close="emit('close')"
  >
    <form class="grid grid-cols-[10rem_1fr] items-center gap-2" autocomplete="off" @submit.prevent>
      <label for="phrase-1">{{ t('Passphrase') }}</label>
      <input id="phrase-1" v-model="first" type="password" class="field" autocomplete="new-password" />
      <label for="phrase-2">{{ t('Again') }}</label>
      <input id="phrase-2" v-model="again" type="password" class="field" autocomplete="new-password" />
    </form>
    <p class="text-fg-muted">
      {{ t('At least 12 characters. It is stored nowhere: whoever loses it cannot open the file.') }}
    </p>
  </ConfirmDialog>
</template>
