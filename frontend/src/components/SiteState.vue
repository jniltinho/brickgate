<script setup>
// The state of one tunnel, and why it is not up.
import { computed } from 'vue'
import { serverText, t, when } from '../i18n'
import { bytes } from '../links'
import { siteOf } from '../sites'

const props = defineProps({ id: String })
const s = computed(() => siteOf(props.id))
const looks = { up: ['bg-ok', 'Up'], down: ['bg-err', 'Down'], missing: ['bg-warn', 'Waits for the file'], off: ['bg-fg-muted', 'Off'] }
</script>

<template>
  <div v-if="s">
    <span class="flex items-center gap-2">
      <span class="size-2.5 flex-none rounded-full" :class="looks[s.state][0]" aria-hidden="true" />
      <b>{{ t(looks[s.state][1]) }}</b>
    </span>
    <div v-if="s.state === 'up'" class="text-fg-muted">
      {{ t('{peer}, since {date}', { peer: s.peer, date: when(Date.parse(s.since)) }) }}<br />
      {{ t('Received {in}, sent {out}', { in: bytes(s.received), out: bytes(s.sent) }) }}
    </div>
    <div v-else-if="s.problem" class="text-err">{{ serverText(s.problem) }}</div>
  </div>
</template>
