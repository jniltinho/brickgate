<script setup>
// What apt writes, as it comes. It follows the end unless somebody scrolled up.
import { computed, nextTick, onMounted, onUnmounted, ref, useTemplateRef } from 'vue'
import { api } from '../api'
import { t } from '../i18n'

const props = defineProps({ job: Object })
const keep = 2000 // lines
const text = ref('')
const error = ref('')
const box = useTemplateRef('box')
let next = 0
let timer
let open = true

// a counter writes over its own line
const lines = computed(() =>
  text.value
    .split('\n')
    .slice(-keep)
    .map((l) => l.replace(/\r+$/, '').split('\r').at(-1)),
)
const tone = (l) =>
  /^(E:|Err:|dpkg: error)/.test(l) ? 'err' : /^(W:|Ign:|dpkg: warning)/.test(l) ? 'warn' : l.startsWith('Setting up ') ? 'ok' : ''

async function load() {
  let more = false
  try {
    const part = await api('GET', `/updates/output?id=${props.job.id}&after=${next}`, undefined, true)
    if (!open) return
    error.value = ''
    if (part.id === props.job.id && part.text) {
      const e = box.value
      const end = e.scrollHeight - e.scrollTop - e.clientHeight < 40
      text.value += part.text
      next = part.next
      more = true
      await nextTick()
      if (end) e.scrollTop = e.scrollHeight
    }
  } catch (e) {
    error.value = e.message
  }
  if (open && (more || error.value || props.job.running)) timer = setTimeout(load, more ? 100 : 1000)
}
onMounted(load)
onUnmounted(() => ((open = false), clearTimeout(timer)))
</script>

<template>
  <!-- eslint-disable-next-line vuejs-accessibility/no-noninteractive-tabindex -->
  <div ref="box" class="terminal" role="log" aria-live="off" tabindex="0" :aria-label="t('Output of apt')">
    <p v-if="error" class="warn">{{ error }}</p>
    <div v-for="(l, i) in lines" :key="i" :class="tone(l)">{{ l || ' ' }}</div>
    <span v-if="job.running" class="terminal-cursor" aria-hidden="true" />
  </div>
</template>
