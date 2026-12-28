<script setup>
// The access log: sign-ins, VPN connections, refusals and what was done with accounts.
import { computed, onMounted, ref } from 'vue'
import { api } from '../api'
import { t, when } from '../i18n'
import { useList } from '../list'
import LoadingState from '../components/LoadingState.vue'
import ListTools from '../components/ListTools.vue'
import SortHead from '../components/SortHead.vue'

const list = ref([])
const loaded = ref(false)
const error = ref('')
onMounted(async () => {
  try {
    list.value = await api('GET', '/events')
  } catch (e) {
    error.value = e.message
  }
  loaded.value = true
})
const pages = useList(
  computed(() =>
    list.value.map((e) => ({ id: e.id, e, sort: e, text: `${e.username} ${e.source} ${e.action} ${e.result}`.toLowerCase() })),
  ),
)
</script>

<template>
  <section class="section fill">
    <ListTools :list="pages" />
    <p v-if="error" class="p-3 text-err" role="alert">{{ error }}</p>
    <LoadingState v-if="!loaded" />
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <SortHead :list="pages" by="at">{{ t('Date') }}</SortHead>
            <SortHead :list="pages" by="username">{{ t('User') }}</SortHead>
            <SortHead :list="pages" by="source">{{ t('From') }}</SortHead>
            <SortHead :list="pages" by="action">{{ t('Action') }}</SortHead>
            <SortHead :list="pages" by="result">{{ t('Result') }}</SortHead>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ e } in pages.shown.value" :key="e.id">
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
