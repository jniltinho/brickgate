<script setup>
// The firewall log as it is written, the newest above.
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Pause, Play, Trash2 } from 'lucide-vue-next'
import { api } from '../api'
import { t } from '../i18n'
import { matches } from '../log'
import LogTable from '../components/LogTable.vue'

const keep = 1000
const list = ref([])
const words = ref('')
const paused = ref(false)
const error = ref('')
let after = ''
let timer
let key = 0
let open = true

async function follow() {
  if (!paused.value) {
    try {
      const page = await api('GET', `/log/live?after=${encodeURIComponent(after)}`, undefined, true)
      after = page.next
      if (page.entries.length) list.value = [...page.entries.map((e) => ({ ...e, key: ++key })).reverse(), ...list.value].slice(0, keep)
      error.value = ''
    } catch (e) {
      error.value = e.message
    }
  }
  if (open) timer = setTimeout(follow, 1000)
}
onMounted(follow)
onUnmounted(() => ((open = false), clearTimeout(timer)))
const shown = computed(() => list.value.filter((e) => matches(e, words.value)))
</script>

<template>
  <section class="section fill">
    <div class="flex items-center gap-2 border-b border-line px-3 py-2">
      <button type="button" class="btn flex items-center gap-1.5" :class="{ 'btn-main': paused }" @click="paused = !paused">
        <component :is="paused ? Play : Pause" class="size-4" />{{ paused ? t('Continue') : t('Pause') }}
      </button>
      <input
        v-model="words"
        type="search"
        class="field w-96"
        :placeholder="t('Filter: 10.0.0.5 tcp -443')"
        :aria-label="t('Filter')"
        :title="t('Words that the line has; with a leading dash, has not')"
      />
      <button type="button" class="btn flex items-center gap-1.5" @click="list = []"><Trash2 class="size-4" />{{ t('Clear') }}</button>
      <span class="ml-auto text-fg-muted">{{ t('{n} of {total}', { n: shown.length, total: list.length }) }}</span>
    </div>
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <div class="scroller"><LogTable :entries="shown" /></div>
    <p v-if="!shown.length" class="p-3 text-fg-muted">{{ t('Nothing yet. Rules with "Log" on, and what no rule allows, appear here.') }}</p>
  </section>
</template>
