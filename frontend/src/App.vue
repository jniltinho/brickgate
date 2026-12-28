<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  LayoutDashboard,
  LogOut,
  ScrollText,
  Network,
  RefreshCw,
  Settings,
  ShieldCheck,
  Tags,
  UserRoundKey,
  Waypoints,
} from 'lucide-vue-next'
import { api, checkSession, config, loadConfig, question, session } from './api'
import { t } from './i18n'
import PreferenceMenus from './components/PreferenceMenus.vue'
import PendingBar from './components/PendingBar.vue'
import ConfirmDialog from './dialogs/ConfirmDialog.vue'
import ToastStack from './components/ToastStack.vue'
import SignInPage from './pages/SignInPage.vue'

// an entry is its label, its address and, when it has more than one page, their tabs
const menu = [
  { label: 'Dashboard', icon: LayoutDashboard, to: '/' },
  {
    label: 'Management',
    icon: Settings,
    items: [
      [
        'System settings',
        '/management/system',
        [
          ['System', '/management/system'],
          ['Console access', '/management/console'],
          ['Shell access', '/management/shell'],
        ],
      ],
      ['Changelog', '/management/changelog'],
      ['Access log', '/management/access-log'],
      ['Backup and restore', '/management/backups'],
      ['Certificate', '/management/certificate'],
    ],
  },
  {
    label: 'Definitions and users',
    icon: Tags,
    items: [
      ['Overview', '/definitions'],
      ['Network definitions', '/definitions/networks'],
      ['Service definitions', '/definitions/services'],
      ['Users', '/definitions/users'],
    ],
  },
  {
    label: 'Interfaces and routing',
    icon: Network,
    items: [
      [
        'Interfaces',
        '/interfaces/interfaces',
        [
          ['Interfaces', '/interfaces/interfaces'],
          ['Hardware', '/interfaces/hardware'],
        ],
      ],
      ['Static routing', '/interfaces/routes'],
    ],
  },
  {
    label: 'Network protection',
    icon: ShieldCheck,
    items: [
      [
        'Firewall',
        '/protection/firewall/rules',
        [
          ['Rules', '/protection/firewall/rules'],
          ['ICMP', '/protection/firewall/icmp'],
          ['Advanced', '/protection/firewall/advanced'],
        ],
      ],
      [
        'NAT',
        '/protection/nat/masquerading',
        [
          ['Masquerading', '/protection/nat/masquerading'],
          ['NAT rules', '/protection/nat/rules'],
        ],
      ],
    ],
  },
  {
    label: 'Remote access',
    icon: UserRoundKey,
    items: [
      [
        'OpenVPN',
        '/remote-access/profiles',
        [
          ['Profiles', '/remote-access/profiles'],
          ['Connections', '/remote-access/connections'],
          ['Settings', '/remote-access/settings'],
        ],
      ],
    ],
  },
  {
    label: 'Site-to-site VPN',
    icon: Waypoints,
    items: [
      ['IPsec', '/site-to-site/ipsec'],
      ['OpenVPN', '/site-to-site/openvpn'],
    ],
  },
  {
    label: 'Logging and reporting',
    icon: ScrollText,
    items: [
      [
        'Firewall log',
        '/logs/firewall/live',
        [
          ['Live log', '/logs/firewall/live'],
          ['Search', '/logs/firewall/search'],
        ],
      ],
    ],
  },
]
const route = useRoute()
const page = computed(() =>
  menu.flatMap((m) => m.items || []).find(([, to, tabs]) => to === route.path || tabs?.some((x) => x[1] === route.path)),
)
const search = ref('')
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
  <SignInPage v-if="session.ready && !session.account" />
  <div v-else-if="session.account" class="flex h-screen flex-col">
    <header class="bar on-bar flex h-14 flex-none items-center justify-between border-b border-line bg-header px-5 text-on-header">
      <div class="flex items-center gap-3 text-xl">
        <img src="/favicon.svg" alt="" class="size-8" />
        <b>go-astaro</b>
      </div>
      <div class="flex items-center gap-1">
        <PreferenceMenus />
        <span class="mx-2 border-l border-current/30 pl-4">{{ session.account.username }}</span>
        <button type="button" class="icon-btn" :title="t('Reload')" :aria-label="t('Reload')" @click="load">
          <RefreshCw class="size-5" />
        </button>
        <button type="button" class="icon-btn" :title="t('Sign out')" :aria-label="t('Sign out')" @click="signOut">
          <LogOut class="size-5" />
        </button>
      </div>
    </header>
    <div class="flex min-h-0 flex-1">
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
            <RouterLink v-for="[label, to] in m.items" :key="to" :to="to" class="menu-item pl-9" :class="{ current: page?.[1] === to }">{{
              t(label)
            }}</RouterLink>
          </template>
        </template>
      </nav>
      <main class="flex-1 overflow-auto p-3">
        <p v-if="config.loaded && !config.applied" class="mb-3 border border-warn bg-warn-soft px-3 py-2 text-fg">
          {{ t('Under development: changes are saved, but nothing is applied to the network of this machine yet.') }}
        </p>
        <PendingBar v-if="config.waiting" :key="config.waiting.revision" />
        <p v-if="error" class="mb-3 border border-err bg-err-soft px-3 py-2 text-fg" role="alert">{{ error }}</p>
        <template v-if="config.loaded">
          <h1
            v-if="page && route.path.match(/^.(management.(system|console|shell)|interfaces|protection|remote-access|site-to-site|logs)/)"
            class="mb-2 text-lg font-semibold text-fg-strong"
          >
            {{ t(page[0]) }}
          </h1>
          <nav v-if="page?.[2]" class="tabs" :aria-label="t(page[0])">
            <RouterLink v-for="[label, to] in page[2]" :key="to" :to="to" class="tab">{{ t(label) }}</RouterLink>
          </nav>
          <RouterView :key="route.path" />
        </template>
      </main>
    </div>
    <ToastStack />
    <ConfirmDialog
      v-if="question.answer"
      :title="t('This may cut you off')"
      :confirm="t('Save anyway')"
      danger
      :action="async () => question.answer(true)"
      @close="(question.answer(false), (question.answer = null))"
    >
      <p>{{ question.text }}</p>
      <p>{{ t('The change is undone in a minute unless somebody who still reaches the console confirms it.') }}</p>
    </ConfirmDialog>
  </div>
</template>
