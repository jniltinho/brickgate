<script setup>
// The menu at the side: one group open at a time, or only the icons, whose groups open beside them.
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ChevronRight, PanelLeftClose, PanelLeftOpen, Search } from 'lucide-vue-next'
import { t } from '../i18n'
import { menu, placeOf } from '../menu'

const KEY = 'go-astaro.menu'
const route = useRoute()
const place = computed(() => placeOf(route.path))
const search = ref('')
const small = ref(localStorage.getItem(KEY) === 'small')
const open = ref('')
const nav = useTemplateRef('nav')
const top = ref(0)
watch(
  () => route.path,
  () => (open.value = small.value ? '' : place.value?.group.label),
  { immediate: true },
)

const shown = computed(() => {
  const w = search.value.trim().toLowerCase()
  const has = (label) => t(label).toLowerCase().includes(w)
  return menu
    .map((m) => {
      if (!w || !m.items || has(m.label)) return m
      // a tab that is found is offered itself
      return { ...m, items: m.items.flatMap((x) => (has(x[0]) ? [x] : (x[2] || []).filter(([label]) => has(label)))) }
    })
    .filter((m) => (m.items ? m.items.length : has(m.label)))
})
const isOpen = (m) => open.value === m.label || (!small.value && !!search.value.trim())

async function resize() {
  small.value = !small.value
  search.value = ''
  open.value = small.value ? '' : place.value?.group.label
  localStorage.setItem(KEY, small.value ? 'small' : 'full')
}
async function toggle(m, e) {
  open.value = open.value === m.label ? '' : m.label
  if (!small.value || !open.value) return
  const box = e.currentTarget.getBoundingClientRect()
  await nextTick()
  const panel = nav.value.querySelector('.menu-items')
  top.value = Math.min(box.top, window.innerHeight - panel.offsetHeight - 8)
  if (e.detail === 0) panel.querySelector('a').focus() // opened with the keyboard
}
// beside the icons the group is a menu: it closes when the attention goes elsewhere
function left(e) {
  if (small.value && !nav.value.contains(e.relatedTarget)) open.value = ''
}
function escape() {
  if (!small.value || !open.value) return
  nav.value.querySelector('[aria-expanded=true]')?.focus()
  open.value = ''
}
</script>

<template>
  <nav
    ref="nav"
    :aria-label="t('Main menu')"
    class="menu on-bar"
    :class="{ small }"
    @focusout="left"
    @mouseleave="small && (open = '')"
    @keydown.esc="escape"
  >
    <div class="menu-search">
      <label v-if="!small" class="relative min-w-0 flex-1">
        <Search class="absolute top-1.5 left-2 size-4 text-fg-muted" aria-hidden="true" />
        <input
          v-model="search"
          type="search"
          class="field w-full !rounded-(--radius) !pl-7"
          :placeholder="t('Search the menu')"
          :aria-label="t('Search the menu')"
        />
      </label>
      <button
        type="button"
        class="icon-btn flex-none"
        :title="small ? t('Show the whole menu') : t('Only the icons')"
        :aria-label="small ? t('Show the whole menu') : t('Only the icons')"
        @click="resize"
      >
        <component :is="small ? PanelLeftOpen : PanelLeftClose" class="size-4" />
      </button>
    </div>
    <div class="menu-list">
      <div v-for="m in shown" :key="m.label" class="menu-group">
        <RouterLink
          v-if="m.to"
          :to="m.to"
          class="menu-head"
          :class="{ here: place?.group === m }"
          :title="small ? t(m.label) : undefined"
          :aria-label="t(m.label)"
          ><component :is="m.icon" class="size-4 flex-none" /><span v-if="!small">{{ t(m.label) }}</span></RouterLink
        >
        <template v-else>
          <button
            type="button"
            class="menu-head"
            :class="{ here: place?.group.label === m.label }"
            :aria-expanded="isOpen(m)"
            :aria-label="t(m.label)"
            :title="small ? t(m.label) : undefined"
            @click="toggle(m, $event)"
          >
            <component :is="m.icon" class="size-4 flex-none" />
            <template v-if="!small"
              ><span class="flex-1 text-left">{{ t(m.label) }}</span><ChevronRight class="menu-arrow size-3.5 flex-none" aria-hidden="true"
            /></template>
          </button>
          <div v-if="isOpen(m)" class="menu-items" :style="small ? { top: top + 'px' } : undefined">
            <b v-if="small" class="menu-title">{{ t(m.label) }}</b>
            <RouterLink
              v-for="[label, to] in m.items"
              :key="to"
              :to="to"
              class="menu-item"
              :class="{ current: place?.entry?.[1] === to || route.path === to }"
              :aria-current="route.path === to || place?.entry?.[1] === to ? 'page' : undefined"
              @click="small && (open = '')"
              >{{ t(label) }}</RouterLink
            >
          </div>
        </template>
      </div>
    </div>
  </nav>
</template>
