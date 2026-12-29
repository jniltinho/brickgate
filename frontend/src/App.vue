<script setup>
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { CircleUserRound, LogOut, RefreshCw } from 'lucide-vue-next'
import { api, checkSession, config, loadConfig, question, session } from './api'
import { t } from './i18n'
import { placeOf } from './menu'
import { mayLeave, panel } from './panel'
import { spinner } from './spinner'
import { allowChoice } from './themes'
import LoadingState from './components/LoadingState.vue'
import MainMenu from './components/MainMenu.vue'
import PreferenceMenus from './components/PreferenceMenus.vue'
import PendingBar from './components/PendingBar.vue'
import ConfirmDialog from './dialogs/ConfirmDialog.vue'
import FactorDialog from './dialogs/FactorDialog.vue'
import FactorSetUp from './components/FactorSetUp.vue'
import ToastStack from './components/ToastStack.vue'
import SetupPage from './pages/SetupPage.vue'
import SignInPage from './pages/SignInPage.vue'

const route = useRoute()
const place = computed(() => placeOf(route.path))
const error = ref('')
const loading = ref(false)
const factor = ref(false) // the dialog of one's own second factor
const turns = spinner(() => loading.value)
const main = useTemplateRef('main')
const still = matchMedia('(prefers-reduced-motion: reduce)').matches // pages then follow each other at once
async function load() {
  loading.value = true
  error.value = ''
  try {
    await loadConfig()
  } catch (e) {
    error.value = e.message
  }
  loading.value = false
}
watch(
  () => !session.account?.must_set_up && session.account?.id,
  (id) => {
    if (id) load()
    else config.loaded = false
  },
)
watch(
  () => config.loaded && config.objects.find((o) => o.kind === 'console'),
  (o) => o && allowChoice(!!o.data.themes),
)
checkSession()

async function signOut() {
  if (!(await mayLeave())) return
  try {
    await api('DELETE', '/session')
    session.account = null
  } catch (e) {
    error.value = e.message
  }
}
</script>

<template>
  <LoadingState v-if="!session.ready" />
  <SetupPage v-else-if="session.setup" />
  <SignInPage v-else-if="!session.account" />
  <main v-else-if="session.account.must_set_up" class="h-screen overflow-auto" style="background: var(--paint-page)">
    <section class="section mx-auto mt-[10vh] w-[42rem]">
      <header class="dialog-head">
        <div class="min-w-0 flex-1">
          <h1 class="text-lg font-semibold">{{ t('Second factor') }}</h1>
          <p class="text-fg-muted">{{ t('This firewall demands one from every account: set it up to go on.') }}</p>
        </div>
        <PreferenceMenus />
      </header>
      <FactorSetUp @done="checkSession">
        <button type="button" class="btn" @click="signOut">{{ t('Sign out') }}</button>
      </FactorSetUp>
    </section>
    <ToastStack />
  </main>
  <div v-else class="flex h-screen flex-col">
    <header class="bar on-bar flex h-10 flex-none items-center justify-between border-b border-line bg-header px-3 text-on-header">
      <div class="flex items-center gap-2 text-base">
        <img src="/favicon.svg" alt="" class="size-6" />
        <b>BrickGate</b>
      </div>
      <div class="flex items-center gap-0.5">
        <button
          type="button"
          class="mr-1 flex items-center gap-1.5 border-r border-current/30 pr-3 hover:underline"
          :title="t('Second factor')"
          @click="factor = true"
        >
          <CircleUserRound class="size-4" aria-hidden="true" />{{ session.account.username }}
        </button>
        <PreferenceMenus />
        <button type="button" class="icon-btn" :title="t('Reload')" :aria-label="t('Reload')" @click="load">
          <RefreshCw class="size-4" :class="turns && 'motion-safe:animate-spin'" />
        </button>
        <button type="button" class="icon-btn" :title="t('Sign out')" :aria-label="t('Sign out')" @click="signOut">
          <LogOut class="size-4" />
        </button>
      </div>
    </header>
    <div class="flex min-h-0 flex-1">
      <MainMenu />
      <div id="panel"></div>
      <main ref="main" class="flex min-w-0 flex-1 flex-col overflow-auto px-3 pb-3">
        <h1 v-if="config.loaded" class="page-title">{{ t((place?.entry || [place?.group.label])[0]) }}</h1>
        <p v-if="config.loaded && !config.applied" class="mb-3 rounded-(--radius) border border-warn bg-warn-soft px-3 py-2 text-fg">
          {{ t('Under development: changes are saved, but nothing is applied to the network of this machine yet.') }}
        </p>
        <PendingBar v-if="config.waiting" :key="config.waiting.revision" />
        <p v-if="error" class="mb-3 rounded-(--radius) border border-err bg-err-soft px-3 py-2 text-fg" role="alert">{{ error }}</p>
        <LoadingState v-if="!config.loaded && !error" />
        <template v-if="config.loaded">
          <nav v-if="place?.entry?.[2]" class="tabs" :aria-label="t(place.entry[0])">
            <RouterLink v-for="[label, to] in place.entry[2]" :key="to" :to="to" class="tab">{{ t(label) }}</RouterLink>
          </nav>
          <RouterView v-slot="{ Component }">
            <Transition name="page" :css="!still" mode="out-in" @before-enter="main.scrollTop = 0">
              <component :is="Component" :key="route.path" />
            </Transition>
          </RouterView>
        </template>
      </main>
    </div>
    <ToastStack />
    <FactorDialog v-if="factor" @close="factor = false" />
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
    <ConfirmDialog
      v-if="panel.answer"
      :key="panel.asked"
      :title="t('Leave without saving?')"
      :confirm="t('Discard the changes')"
      :cancel="t('Keep editing')"
      danger
      :action="async () => panel.answer(true)"
      @close="(panel.answer(false), (panel.answer = null))"
    >
      <p>{{ t('What was typed in the form is lost.') }}</p>
    </ConfirmDialog>
  </div>
</template>
