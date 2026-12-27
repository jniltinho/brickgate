<script setup>
import { computed, ref, watch } from 'vue'
import { LayoutDashboard, LogOut, RefreshCw, Settings, Tags } from 'lucide-vue-next'
import { api, checkSession, config, loadConfig, session } from './api'
import { lang, languages, setLang, t } from './i18n'
import SignInPage from './pages/SignInPage.vue'
import { setTheme, theme, themes } from './themes'

const menu = [
  { label: 'Dashboard', icon: LayoutDashboard, to: '/' },
  { label: 'Management', icon: Settings, items: [['Changelog', '/management/changelog']] },
  {
    label: 'Definitions',
    icon: Tags,
    items: [
      ['Network definitions', '/definitions/networks'],
      ['Service definitions', '/definitions/services'],
    ],
  },
]
const search = ref('')
const shown = computed(() => {
  const w = search.value.trim().toLowerCase()
  const has = (label) => t(label).toLowerCase().includes(w)
  return menu
    .map((m) => (!m.items || has(m.label) ? m : { ...m, items: m.items.filter(([label]) => has(label)) }))
    .filter((m) => (m.items ? m.items.length : has(m.label)))
})
const error = ref('')
async function load() {
  error.value = ''
  try {
    await loadConfig()
  } catch (e) {
    error.value = e.message
  }
}
watch(
  () => session.account?.id,
  (id) => {
    if (id) load()
    else config.loaded = false
  },
)
checkSession()

async function signOut() {
  try {
    await api('DELETE', '/session')
    session.account = null
  } catch (e) {
    error.value = e.message
  }
}
</script>

<template>
  <div class="flex h-screen flex-col">
    <header class="bar on-bar flex h-14 flex-none items-center justify-between border-b border-line bg-header px-5 text-on-header">
      <div class="flex items-center gap-3 text-xl">
        <img src="/favicon.svg" alt="" class="size-8" />
        <b>go-astaro</b>
      </div>
      <div class="flex items-center gap-4">
        <select class="field" :value="lang" :aria-label="t('Language')" @change="setLang($event.target.value)">
          <option v-for="[id, name] in languages" :key="id" :value="id">{{ name }}</option>
        </select>
        <select class="field" :value="theme" :aria-label="t('Theme')" @change="setTheme($event.target.value)">
          <option v-for="x in themes" :key="x.id" :value="x.id">{{ x.name }}</option>
        </select>
        <template v-if="session.account">
          <span>{{ session.account.username }}</span>
          <button type="button" :title="t('Reload')" :aria-label="t('Reload')" @click="load"><RefreshCw class="size-5" /></button>
          <button type="button" :title="t('Sign out')" :aria-label="t('Sign out')" @click="signOut"><LogOut class="size-5" /></button>
        </template>
      </div>
    </header>
    <SignInPage v-if="session.ready && !session.account" />
    <div v-else-if="session.account" class="flex min-h-0 flex-1">
      <nav :aria-label="t('Main menu')" class="on-bar w-60 flex-none overflow-auto border-r border-line bg-nav text-on-nav">
        <div class="p-2">
          <input
            v-model="search"
            type="search"
            class="field w-full"
            :placeholder="t('Search the menu')"
            :aria-label="t('Search the menu')"
          />
        </div>
        <template v-for="m in shown" :key="m.label">
          <RouterLink v-if="m.to" :to="m.to" class="menu-item font-semibold"
            ><component :is="m.icon" class="size-4" />{{ t(m.label) }}</RouterLink
          >
          <template v-else>
            <div class="menu-item font-semibold"><component :is="m.icon" class="size-4" />{{ t(m.label) }}</div>
            <RouterLink v-for="[label, to] in m.items" :key="to" :to="to" class="menu-item pl-9">{{ t(label) }}</RouterLink>
          </template>
        </template>
      </nav>
      <main class="flex-1 overflow-auto p-3">
        <p v-if="config.loaded && !config.applied" class="mb-3 border border-warn bg-warn-soft px-3 py-2 text-fg">
          {{ t('Under development: changes are saved, but nothing is applied to the network of this machine yet.') }}
        </p>
        <p v-if="error" class="mb-3 border border-err bg-err-soft px-3 py-2 text-fg" role="alert">{{ error }}</p>
        <RouterView v-if="config.loaded" />
      </main>
    </div>
  </div>
</template>
