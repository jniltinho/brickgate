<script setup>
// The file of a tunnel: the server end makes it, the client end receives it.
import { ref } from 'vue'
import { api, download } from '../api'
import { t } from '../i18n'
import { loadSites, siteOf } from '../sites'
import { toast } from '../toast'
import ConfirmDialog from './ConfirmDialog.vue'

const props = defineProps({ site: Object })
const emit = defineEmits(['close'])
const server = props.site.data.role === 'server'
const text = ref('')

async function pick(e) {
  text.value = (await e.target.files[0]?.text()) || ''
}
async function act() {
  const path = `/sites/${props.site.id}/file`
  if (server) {
    download(await api('POST', path), `${props.site.name}.ovpn`)
    toast(t('The file for the other end of {name} was made', { name: props.site.name }))
  } else {
    await api('PUT', path, { text: text.value })
    toast(t('The file of {name} is in use', { name: props.site.name }))
  }
  loadSites()
}
</script>

<template>
  <ConfirmDialog
    :title="server ? t('File for the other end of {name}', { name: site.name }) : t('File of the other end of {name}', { name: site.name })"
    :confirm="server ? t('Make and download') : t('Use this file')"
    :action="act"
    @close="emit('close')"
  >
    <template v-if="server">
      <p>{{ t('The other firewall imports this file. It has a key: send it by a safe way and delete it afterwards.') }}</p>
      <p v-if="siteOf(site.id)?.state !== 'missing'" class="mt-2 text-warn">
        {{ t('The file made before stops working, and the tunnel is down until the other end has the new one.') }}
      </p>
    </template>
    <template v-else>
      <label for="site-file" class="mb-1 block">{{ t('The file that the server end made') }}</label>
      <input id="site-file" type="file" accept=".ovpn" class="field w-full" @change="pick" />
    </template>
  </ConfirmDialog>
</template>
