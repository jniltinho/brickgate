<script setup>
// Over a list: its search, what can be done with the chosen lines, and its pages.
import { ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { t } from '../i18n'
import { sizes } from '../list'
import ActionsMenu from './ActionsMenu.vue'

defineProps({ list: Object, actions: Array, searched: Boolean, title: String }) // searched: the page has a search of its own; title: it is the head of its card
</script>

<template>
  <div class="flex items-center gap-2" :class="title ? 'section-title' : 'flex-wrap border-b border-line px-3 py-2'">
    <h2 v-if="title" class="mr-2">{{ title }}</h2>
    <slot />
    <input v-if="!searched" v-model="list.state.find" type="search" class="field w-64" :placeholder="t('Find')" :aria-label="t('Find')" />
    <ActionsMenu
      v-if="actions && list.chosen.size"
      :of="t('the chosen ones')"
      :label="t('Chosen: {n}', { n: list.chosen.size })"
      :actions="actions"
    />
    <div class="ml-auto flex items-center gap-1.5 font-normal">
      <span class="text-fg-muted" aria-live="polite">{{
        t('{n} of {total}', { n: list.found.value.length, total: list.total.value })
      }}</span>
      <select v-model.number="list.size.value" class="field" :aria-label="t('Lines per page')" :title="t('Lines per page')">
        <option v-for="n in sizes" :key="n" :value="n">{{ n }}</option>
      </select>
      <button
        type="button"
        class="btn px-1.5"
        :disabled="list.page.value < 2"
        :title="t('Previous page')"
        :aria-label="t('Previous page')"
        @click="list.state.page = list.page.value - 1"
      >
        <ChevronLeft class="size-4" />
      </button>
      <span class="tabular-nums">{{ list.page.value }} / {{ list.pages.value }}</span>
      <button
        type="button"
        class="btn px-1.5"
        :disabled="list.page.value >= list.pages.value"
        :title="t('Next page')"
        :aria-label="t('Next page')"
        @click="list.state.page = list.page.value + 1"
      >
        <ChevronRight class="size-4" />
      </button>
    </div>
  </div>
</template>
