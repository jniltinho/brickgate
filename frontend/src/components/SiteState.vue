<script setup>
// The state of one tunnel, and why it is not up.
import { computed } from 'vue'
import { Copy } from 'lucide-vue-next'
import { serverText, t, when } from '../i18n'
import { bytes } from '../links'
import { siteOf } from '../sites'
import { toast, toastError } from '../toast'

const props = defineProps({ id: String })
const s = computed(() => siteOf(props.id))
const looks = {
  up: ['bg-ok', 'Up'],
  partial: ['bg-warn', 'Partly up'],
  down: ['bg-err', 'Down'],
  missing: ['bg-warn', 'Waits for the file or key'],
  off: ['bg-fg-muted', 'Off'],
}

async function copy() {
  try {
    await navigator.clipboard.writeText(s.value.public_key)
    toast(t('The public key was copied'))
  } catch {
    toastError(new Error(t('The browser did not let it be copied: select it and copy it by hand')))
  }
}
</script>

<template>
  <div v-if="s">
    <span class="flex items-center gap-2">
      <span class="size-2.5 flex-none rounded-full" :class="looks[s.state][0]" aria-hidden="true" />
      <b>{{ t(looks[s.state][1]) }}</b>
    </span>
    <div v-if="['up', 'partial'].includes(s.state)" class="text-fg-muted">
      {{ t(s.public_key ? '{peer}, last handshake {date}' : '{peer}, since {date}', { peer: s.peer, date: when(Date.parse(s.since)) })
      }}<br />
      {{ t('Received {in}, sent {out}', { in: bytes(s.received), out: bytes(s.sent) }) }}
    </div>
    <div v-if="s.missing" class="text-warn">{{ t('Not up: {networks}', { networks: s.missing.join('; ') }) }}</div>
    <div v-if="s.problem && s.state !== 'up'" class="text-err">
      {{ serverText(s.problem) }}
      <span v-if="s.offered">({{ t('the other end offers {ciphers}', { ciphers: s.offered }) }})</span>
    </div>
    <div v-if="s.public_key">
      <span class="text-fg-muted">{{ t('Public key of this end') }}</span>
      <span class="flex items-center gap-1">
        <code class="break-all">{{ s.public_key }}</code>
        <button type="button" class="refbtn" :title="t('Copy the public key')" :aria-label="t('Copy the public key')" @click="copy">
          <Copy class="size-4" />
        </button>
      </span>
    </div>
  </div>
</template>
