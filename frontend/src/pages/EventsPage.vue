<script setup>
// The access log: sign-ins, VPN connections, refusals and what was done with accounts.
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import { t, when } from '../i18n'

const list = ref([])
const loaded = ref(false)
const error = ref('')
const search = ref('')
onMounted(async () => {
  try {
    list.value = await api('GET', '/events')
  } catch (e) {
    error.value = e.message
  }
  loaded.value = true
})
const rows = computed(() => {
  const words = search.value.toLowerCase().split(/\s+/).filter(Boolean)
  return list.value.filter((e) => words.every((w) => `${e.username} ${e.source} ${e.action} ${e.result}`.toLowerCase().includes(w)))
})
</script>

<template>
  <section class="section fill">
    <div class="flex items-center gap-2 border-b border-line p-2">
      <input v-model="search" type="search" class="field w-72" :placeholder="t('Find')" :aria-label="t('Find')" />
      <span class="ml-auto text-fg-muted" aria-live="polite">{{ t('{n} of {total}', { n: rows.length, total: list.length }) }}</span>
    </div>
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <p v-if="!loaded" class="loading">{{ t('Loading…') }}</p>
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <th>{{ t('Date') }}</th>
            <th>{{ t('User') }}</th>
            <th>{{ t('From') }}</th>
            <th>{{ t('Action') }}</th>
            <th>{{ t('Result') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="e in rows" :key="e.id">
            <td class="whitespace-nowrap">{{ when(e.at) }}</td>
            <td class="font-semibold">{{ e.username }}</td>
            <td>{{ e.source }}</td>
            <td>{{ e.action }}</td>
            <td :class="{ 'text-err': e.result.startsWith('refused') }">{{ e.result }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
