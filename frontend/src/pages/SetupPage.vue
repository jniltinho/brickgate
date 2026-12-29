<script setup>
// The first setup of a new machine: opened with the code on its screen, one subject for each step, applied as one change
// that this page has to confirm.
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, useTemplateRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Check, CircleAlert, LoaderCircle, TriangleAlert } from 'lucide-vue-next'
import { api, session } from '../api'
import ApplianceFront from '../components/ApplianceFront.vue'
import BrickWall from '../components/BrickWall.vue'
import ChoiceField from '../components/ChoiceField.vue'
import LoadingState from '../components/LoadingState.vue'
import NetworkDrawing from '../components/NetworkDrawing.vue'
import PasswordField from '../components/PasswordField.vue'
import PreferenceMenus from '../components/PreferenceMenus.vue'
import ToastStack from '../components/ToastStack.vue'
import { lang, languages, setLang, t, useBrowserLang } from '../i18n'

const KEY = 'brickgate.setup'
const router = useRouter()
const still = matchMedia('(prefers-reduced-motion: reduce)').matches
const zones = Intl.supportedValuesOf('timeZone')

const steps = computed(() => [
  { id: 'welcome', name: t('Welcome'), title: t('Set up this firewall') },
  { id: 'admin', name: t('Administrator'), title: t('Who manages this firewall?'), fields: ['user', 'password', 'hostname', 'time_zone'] },
  {
    id: 'internet',
    name: t('Internet'),
    title: t('How does it reach the Internet?'),
    fields: ['external', 'external_address', 'gateway', 'name_servers'],
  },
  { id: 'inside', name: t('Internal network'), title: t('What do the computers inside get?'), fields: ['dhcp', 'dns'] },
  { id: 'access', name: t('Access'), title: t('What may they reach outside?'), fields: ['rules'] },
  { id: 'review', name: t('Review'), title: t('Is this right?') },
])
const at = ref(0)
const ahead = ref(true)
const step = computed(() => steps.value[at.value])
const state = ref(null) // what the server knows of the machine
const stage = ref('loading') // steps, applying, done
const code = ref('')
const password = ref('')
const issues = ref({})
const error = ref('')
const problem = ref('') // why the last change was not kept
const busy = ref(false)
const noLease = ref(false)
let applied = 0 // the revision that waits
const address = location.origin
const heading = useTemplateRef('heading')
const codeField = useTemplateRef('codeField')

const a = reactive({
  user: 'admin',
  hostname: '',
  time_zone: '',
  external: '',
  mode: 'dhcp',
  address: '',
  gateway: '',
  name_servers: '',
  give: true,
  pool: '',
  dns: true,
  rules: 'web',
})
watch(a, () => sessionStorage.setItem(KEY, JSON.stringify(a))) // everything but the password

const uplink = computed(() => a.mode !== 'later' && !!a.external)
const answers = () => ({
  user: a.user.trim(),
  password: password.value,
  hostname: a.hostname.trim(),
  time_zone: a.time_zone.trim(),
  external: uplink.value ? a.external : '',
  external_address: uplink.value ? (a.mode === 'dhcp' ? 'dhcp' : a.address.trim()) : '',
  gateway: uplink.value && a.mode === 'fixed' ? a.gateway.trim() : '',
  name_servers: uplink.value ? a.name_servers.trim() : '',
  dhcp: a.give ? a.pool.trim() : '',
  dns: a.dns,
  rules: uplink.value ? a.rules : '',
})

const modes = computed(() => [
  { value: 'dhcp', title: t('Automatically (DHCP)'), about: t('The router or the provider gives the address. This is the usual one.') },
  { value: 'fixed', title: t('With a fixed address'), about: t('The provider told you an address, a gateway and name servers.') },
  { value: 'later', title: t('Not now'), about: t('Only the internal network is set up. The card outside is added in the console.') },
])
const accesses = computed(() => [
  { value: 'web', title: t('Web pages'), about: t('HTTP, HTTPS and DNS pass, and nothing else. More is opened with rules.') },
  { value: 'all', title: t('Everything'), about: t('Every connection from inside passes. None from outside does.') },
  { value: 'none', title: t('Nothing'), about: t('Nothing passes until you write the first rule.') },
])
const after = computed(() => [
  [t('Write the first rules'), '/protection/firewall/rules'],
  [t('Name your networks and servers'), '/definitions/networks'],
  [t('Import from UTM 9'), '/management/import'],
  [t('Restore a backup'), '/management/backups'],
  [t('Let people in with a VPN'), '/remote-access/profiles'],
])
const labelOf = (list, value) => list.find((o) => o.value === value)?.title

const review = computed(() => [
  [1, t('Administrator'), a.user],
  [1, t('Name of the firewall'), a.hostname],
  [1, t('Time zone'), a.time_zone],
  [
    2,
    t('Internet'),
    uplink.value ? `${a.external}, ${a.mode === 'dhcp' ? 'DHCP' : `${a.address}, ${t('gateway')} ${a.gateway}`}` : t('Not now'),
  ],
  ...(uplink.value ? [[2, t('Name servers'), a.name_servers || t('Those of DHCP')]] : []),
  [0, t('Internal network'), `${state.value.internal}, ${state.value.address}`],
  [3, t('Addresses by DHCP'), a.give ? a.pool : t('None')],
  [3, t('Names (DNS)'), a.dns ? t('The firewall answers') : t('The firewall does not answer')],
  [4, t('From inside to outside'), uplink.value ? labelOf(accesses.value, a.rules) : t('Nothing')],
  [0, t('Console'), t('Only from the internal network; SSH stays closed')],
])

let active = true
const LIMIT = 15_000 // a connection that the change cut off never says so
const wait = (ms) => new Promise((r) => setTimeout(r, ms))
onUnmounted(() => (active = false))

function finished() {
  sessionStorage.removeItem(KEY)
  password.value = ''
  stage.value = 'done'
  focusTitle()
}
const focusTitle = () => nextTick(() => (step.value.id === 'welcome' && stage.value === 'steps' ? codeField : heading).value?.focus())

// refused says whether an answer means that the page goes elsewhere
function refused(e) {
  if (e.status === 401) {
    code.value = ''
    at.value = 0
    stage.value = 'steps'
    error.value = state.value ? t('The session ended: type the code that the screen shows now. Your answers are still here.') : ''
    focusTitle()
    return true
  }
  if (e.status === 404) {
    finished()
    return true
  }
  return false
}

async function load() {
  state.value = await api('GET', '/setup', undefined, false, LIMIT)
  const s = state.value
  if (!a.hostname) a.hostname = s.hostname
  if (!a.time_zone)
    a.time_zone = /^(Etc\/)?(UTC|UCT|GMT)?$/.test(s.time_zone) ? Intl.DateTimeFormat().resolvedOptions().timeZone : s.time_zone
  if (!s.cards.some((c) => c.name === a.external)) a.external = (s.cards.find((c) => c.carrier) || s.cards[0])?.name || ''
  if (!s.cards.length) a.mode = 'later'
  if (!a.pool) {
    a.pool = s.pool
    a.give = !!s.pool && !s.other
  }
  problem.value = s.problem
}

onMounted(async () => {
  useBrowserLang()
  try {
    Object.assign(a, JSON.parse(sessionStorage.getItem(KEY) || '{}'))
  } catch {
    // not ours: the usual answers stay
  }
  try {
    await load()
    if (state.value.waiting) return follow(state.value.waiting.revision)
    at.value = 1 // the password is asked for again
  } catch (e) {
    if (refused(e)) return
    error.value = e.message
  }
  stage.value = 'steps'
  focusTitle()
})

function go(to) {
  ahead.value = to > at.value
  at.value = to
  error.value = ''
  issues.value = {}
}
function show(list) {
  issues.value = Object.fromEntries(list.map((i) => [i.field, i.message]))
  nextTick(() => document.querySelector('.setup [aria-invalid="true"]')?.focus())
}

async function next() {
  busy.value = true
  error.value = ''
  try {
    if (step.value.id === 'welcome') {
      await api('POST', '/setup/session', { code: code.value })
      code.value = ''
      await load()
    } else if (step.value.id === 'review') {
      return await apply()
    } else {
      await api('POST', '/setup/check', answers())
    }
    go(at.value + 1)
  } catch (e) {
    // the server looks at every answer; those of the steps to come are not given yet
    const mine = e.issues?.filter((i) => step.value.fields?.includes(i.field)) || []
    if (mine.length) show(mine)
    else if (e.issues?.length) go(at.value + 1)
    else if (step.value.id === 'welcome' || !refused(e)) error.value = e.message
  } finally {
    busy.value = false
  }
}

async function apply() {
  problem.value = ''
  try {
    follow((await api('POST', '/setup/apply', answers(), false, LIMIT)).revision)
  } catch (e) {
    if (e.status === 0) return lost(e)
    const to = steps.value.findIndex((s) => s.fields?.includes(e.issues?.[0]?.field))
    if (to > 0) {
      go(to)
      show(e.issues)
    } else if (!refused(e)) error.value = e.message
  }
}

// lost: the network may change before the answer arrives. The firewall knows what came of the change, and is asked
async function lost(e) {
  stage.value = 'applying'
  noLease.value = false
  focusTitle()
  for (let answers = 0; active && answers < 5;) {
    try {
      await load()
      if (state.value.waiting) return follow(state.value.waiting.revision)
      if (problem.value) return back()
      answers++ // it may still be at it
    } catch (e) {
      if (refused(e)) return
    }
    await wait(1500)
  }
  error.value = e.message
  stage.value = 'steps'
  focusTitle()
}

// follow confirms the change as soon as the server agrees: over a new connection, and with an address outside
async function follow(revision) {
  stage.value = 'applying'
  noLease.value = false
  applied = revision
  focusTitle()
  while (active && stage.value === 'applying') {
    if (await confirm(revision)) return
    await wait(1500)
  }
}
async function confirm(revision, anyway = false) {
  try {
    await api('POST', '/setup/confirm', { revision, anyway }, false, LIMIT)
    finished()
    return true
  } catch (e) {
    if (e.need === 'lease') {
      noLease.value = true
      return false
    }
    if (e.status === 421 || e.status === 0 || e.status >= 500) return false // an old connection, or the network is changing
    if (refused(e)) return true
    return back(e.issues[0]?.message)
  }
}
const finishNow = () => confirm(applied, true)
async function back(why) {
  try {
    await load()
  } catch (e) {
    if (refused(e)) return true
  }
  problem.value ||= why || t('The change was undone, because this page did not confirm it in time.')
  at.value = steps.value.length - 1
  stage.value = 'steps'
  focusTitle()
  return true
}

const drawing = computed(() => ({
  host: a.hostname,
  outside: state.value && uplink.value ? { card: a.external, address: a.mode === 'dhcp' ? 'DHCP' : a.address } : null,
  inside: { card: state.value?.internal, address: state.value?.address, pool: state.value && a.give },
  open: state.value && uplink.value ? a.rules : 'none',
  busy: stage.value === 'applying',
  done: stage.value === 'done',
}))

// the front of the machine; before the code nothing is told of its cards
const front = computed(() => {
  const x = state.value
  const done = stage.value === 'done'
  if (!x || (at.value === 0 && stage.value === 'steps'))
    return { state: error.value ? 'wrong' : 'setup', text: t('Waiting for the code'), ports: [{ name: '1' }, { name: '2' }] }
  const cards = [{ name: x.internal, part: 'LAN', on: true }]
  for (const c of x.cards)
    cards.push({ name: c.name, part: uplink.value && c.name === a.external ? 'WAN' : '', on: uplink.value && c.name === a.external })
  return {
    host: a.hostname,
    text: done ? x.address : stage.value === 'applying' ? t('Setting up…') : `${t('Step')} ${at.value + 1}/${steps.value.length}`,
    ports: cards.slice(0, 6), // as many as fit
    state: done ? 'ready' : stage.value === 'applying' ? 'busy' : problem.value || error.value ? 'wrong' : 'setup',
  }
})

async function leave(to = '/') {
  await router.replace(to)
  session.setup = false
}
</script>

<template>
  <main class="setup relative h-screen overflow-auto" style="background: var(--paint-page)">
    <BrickWall :refused="!!error || !!problem" />
    <LoadingState v-if="stage === 'loading'" />
    <section v-else class="unit section">
      <ApplianceFront v-bind="front" />
      <div class="body">
        <nav class="rail" :aria-label="t('Steps of the setup')">
          <ol class="steps">
            <li
              v-for="(s, i) in steps"
              :key="s.id"
              :class="{ past: i < at || stage !== 'steps' }"
              :aria-current="i === at && stage === 'steps' ? 'step' : undefined"
            >
              <span class="dot"
                ><Check v-if="i < at || stage !== 'steps'" class="size-3.5" aria-hidden="true" /><template v-else>{{
                  i + 1
                }}</template></span
              >{{ s.name }}
            </li>
          </ol>
          <div v-if="at > 0 || stage !== 'steps'" class="flex gap-1"><PreferenceMenus /></div>
        </nav>

        <form v-if="stage === 'steps'" class="pane" novalidate autocomplete="off" @submit.prevent="next">
          <Transition :name="ahead ? 'ahead' : 'behind'" :css="!still" mode="out-in" @enter="focusTitle">
            <div :key="step.id" class="content">
              <h1 ref="heading" tabindex="-1">{{ step.title }}</h1>

              <template v-if="step.id === 'welcome'">
                <p class="about">
                  {{ t('Six short steps, and nothing changes before the last one. Type the code that the screen of the firewall shows.') }}
                </p>
                <div>
                  <label for="code">{{ t('Setup code') }}</label>
                  <input
                    id="code"
                    ref="codeField"
                    v-model.trim="code"
                    class="field code"
                    autocapitalize="characters"
                    autocomplete="off"
                    spellcheck="false"
                    maxlength="12"
                    placeholder="XXXX-XXXX"
                    :aria-invalid="!!error"
                    aria-describedby="setup-error"
                  />
                </div>
                <div class="grid grid-cols-2 gap-4">
                  <div>
                    <label for="lang">{{ t('Language') }}</label>
                    <select id="lang" :value="lang" class="field w-full" @change="setLang($event.target.value)">
                      <option v-for="[id, name] in languages" :key="id" :value="id">{{ name }}</option>
                    </select>
                  </div>
                </div>
              </template>

              <template v-else-if="step.id === 'admin'">
                <p class="about">{{ t('This account signs in to the console and may change everything.') }}</p>
                <div class="grid grid-cols-2 gap-4">
                  <div>
                    <label for="user">{{ t('User name') }}</label>
                    <input
                      id="user"
                      v-model="a.user"
                      class="field w-full"
                      autocapitalize="none"
                      spellcheck="false"
                      :aria-invalid="!!issues.user"
                    />
                    <p v-if="issues.user" class="text-err">{{ issues.user }}</p>
                  </div>
                  <div>
                    <label for="password">{{ t('Password') }}</label>
                    <PasswordField v-model="password" input-id="password" :invalid="!!issues.password" />
                    <p v-if="issues.password" class="text-err">{{ issues.password }}</p>
                  </div>
                  <div>
                    <label for="hostname">{{ t('Name of the firewall') }}</label>
                    <input id="hostname" v-model="a.hostname" class="field w-full" spellcheck="false" :aria-invalid="!!issues.hostname" />
                    <p v-if="issues.hostname" class="text-err">{{ issues.hostname }}</p>
                  </div>
                  <div>
                    <label for="time_zone">{{ t('Time zone') }}</label>
                    <input
                      id="time_zone"
                      v-model="a.time_zone"
                      class="field w-full"
                      list="zones"
                      spellcheck="false"
                      :aria-invalid="!!issues.time_zone"
                    />
                    <datalist id="zones"><option v-for="z in zones" :key="z" :value="z" /></datalist>
                    <p v-if="issues.time_zone" class="text-err">{{ issues.time_zone }}</p>
                  </div>
                </div>
              </template>

              <template v-else-if="step.id === 'internet'">
                <p class="about">{{ t('The card with the cable of the router or of the provider.') }}</p>
                <p v-if="!state.cards.length" class="note">
                  <TriangleAlert class="size-5 flex-none text-warn" />{{
                    t('This machine has no other card. A firewall between two networks needs two.')
                  }}
                </p>
                <template v-else>
                  <ChoiceField v-model="a.mode" name="mode" :legend="t('Address outside')" :options="modes" />
                  <div v-if="a.mode !== 'later'" class="grid grid-cols-2 gap-4">
                    <div>
                      <label for="external">{{ t('Network card') }}</label>
                      <select id="external" v-model="a.external" class="field w-full" :aria-invalid="!!issues.external">
                        <option v-for="c in state.cards" :key="c.name" :value="c.name">
                          {{ c.name }} ({{ c.mac }}){{ c.up && !c.carrier ? `, ${t('no cable')}` : '' }}
                        </option>
                      </select>
                      <p v-if="issues.external" class="text-err">{{ issues.external }}</p>
                    </div>
                    <template v-if="a.mode === 'fixed'">
                      <div>
                        <label for="external_address">{{ t('Address and network') }}</label>
                        <input
                          id="external_address"
                          v-model="a.address"
                          class="field w-full"
                          spellcheck="false"
                          placeholder="203.0.113.10/24"
                          :aria-invalid="!!issues.external_address"
                        />
                        <p v-if="issues.external_address" class="text-err">{{ issues.external_address }}</p>
                      </div>
                      <div>
                        <label for="gateway">{{ t('Gateway') }}</label>
                        <input
                          id="gateway"
                          v-model="a.gateway"
                          class="field w-full"
                          spellcheck="false"
                          placeholder="203.0.113.1"
                          :aria-invalid="!!issues.gateway"
                        />
                        <p v-if="issues.gateway" class="text-err">{{ issues.gateway }}</p>
                      </div>
                    </template>
                    <div>
                      <label for="name_servers">{{ t('Name servers') }}</label>
                      <input
                        id="name_servers"
                        v-model="a.name_servers"
                        class="field w-full"
                        spellcheck="false"
                        :aria-invalid="!!issues.name_servers"
                      />
                      <p v-if="issues.name_servers" class="text-err">{{ issues.name_servers }}</p>
                      <p v-else class="text-fg-muted">
                        {{
                          a.mode === 'dhcp'
                            ? t('Empty: those that DHCP gives. More than one: with a comma.')
                            : t('More than one: with a comma.')
                        }}
                      </p>
                    </div>
                  </div>
                </template>
              </template>

              <template v-else-if="step.id === 'inside'">
                <p class="about">
                  {{
                    t('The firewall is {address} on the card {card}, as chosen at its screen. It can be changed later in the console.', {
                      address: state.address,
                      card: state.internal,
                    })
                  }}
                </p>
                <div>
                  <label class="check"
                    ><input v-model="a.give" type="checkbox" class="size-4" />{{ t('Give addresses to the computers (DHCP)') }}</label
                  >
                  <p class="text-fg-muted">{{ t('A computer that is plugged in works without settings of its own.') }}</p>
                </div>
                <p v-if="state.other" class="note">
                  <TriangleAlert class="size-5 flex-none text-warn" />
                  <span>{{
                    t('{address} gives addresses in this network already. Two would disturb each other: turn that one off first.', {
                      address: state.other,
                    })
                  }}</span>
                </p>
                <div v-if="a.give">
                  <label for="dhcp">{{ t('From the first address to the last') }}</label>
                  <input id="dhcp" v-model="a.pool" class="field w-80" spellcheck="false" :aria-invalid="!!issues.dhcp" />
                  <p v-if="issues.dhcp" class="text-err">{{ issues.dhcp }}</p>
                </div>
                <div>
                  <label class="check"
                    ><input v-model="a.dns" type="checkbox" class="size-4" />{{ t('Answer their questions for names (DNS)') }}</label
                  >
                  <p class="text-fg-muted">{{ t('The firewall finds the names for them and remembers the answers.') }}</p>
                  <p v-if="issues.dns" class="text-err">{{ issues.dns }}</p>
                </div>
              </template>

              <template v-else-if="step.id === 'access'">
                <p class="about">
                  {{
                    uplink
                      ? t('This makes the first rule, which you can change at any time.')
                      : t('Without a way to the Internet there is nothing to open yet: write the rules in the console.')
                  }}
                </p>
                <ChoiceField v-if="uplink" v-model="a.rules" name="rules" :legend="t('From inside to outside')" :options="accesses" />
                <p v-if="issues.rules" class="text-err">{{ issues.rules }}</p>
              </template>

              <template v-else>
                <p v-if="problem" class="note err" role="alert">
                  <CircleAlert class="size-5 flex-none text-err" /><span class="inline-block first-letter:uppercase">{{ problem }}</span>
                </p>
                <p class="about">{{ t('Everything is put in use at once, and undone after three minutes if this page is cut off.') }}</p>
                <dl class="review">
                  <template v-for="[to, label, text] in review" :key="label">
                    <dt>{{ label }}</dt>
                    <dd>{{ text }}</dd>
                    <button v-if="to" type="button" class="linkbtn" :aria-label="`${t('Change')}: ${label}`" @click="go(to)">
                      {{ t('Change') }}
                    </button>
                    <span v-else />
                  </template>
                </dl>
              </template>

              <p id="setup-error" class="min-h-5 text-err first-letter:uppercase" aria-live="polite">{{ error }}</p>
            </div>
          </Transition>
          <footer class="foot">
            <button v-if="at > 1" type="button" class="btn" :disabled="busy" @click="go(at - 1)">{{ t('Back') }}</button>
            <span class="flex-1" />
            <button type="submit" class="btn btn-main min-w-28" :disabled="busy">
              {{ step.id === 'review' ? t('Set up') : t('Next') }}
            </button>
          </footer>
        </form>

        <div v-else-if="stage === 'applying'" class="pane">
          <div class="content">
            <h1 ref="heading" tabindex="-1">{{ t('Setting up…') }}</h1>
            <p class="flex items-center gap-2.5" role="status">
              <LoaderCircle class="size-5 flex-none text-link motion-safe:animate-spin" aria-hidden="true" />
              {{
                noLease
                  ? t('The rules and the services are in use. Waiting for an address from the network outside…')
                  : t('The cards, the rules and the services are being put in use…')
              }}
            </p>
            <template v-if="noLease">
              <p class="text-fg-muted">
                {{
                  t(
                    'Is the cable in the right card, and the router on? You can also finish now: the firewall takes the address whenever it comes.',
                  )
                }}
              </p>
              <div><button type="button" class="btn" @click="finishNow">{{ t('Finish without it') }}</button></div>
            </template>
          </div>
        </div>

        <div v-else class="pane">
          <div class="content">
            <h1 ref="heading" tabindex="-1">{{ t('The firewall is ready') }}</h1>
            <p class="about">{{ t('Sign in as {user}. The console stays at this address:', { user: a.user }) }}</p>
            <p class="font-mono text-lg select-all">{{ address }}</p>
            <div>
              <h2 class="mb-1 font-semibold">{{ t('What may come next') }}</h2>
              <ul class="grid gap-1">
                <li v-for="[label, to] in after" :key="to">
                  <button type="button" class="linkbtn" @click="leave(to)">{{ label }}</button>
                </li>
              </ul>
            </div>
          </div>
          <footer class="foot">
            <span class="flex-1" /><button type="button" class="btn btn-main min-w-28" @click="leave()">
              {{ t('Go to the sign-in') }}
            </button>
          </footer>
        </div>
        <aside class="aside"><NetworkDrawing v-bind="drawing" /></aside>
      </div>
    </section>
    <ToastStack />
  </main>
</template>

<style scoped>
/* one box: the front of the machine, and under it columns of one height, so that nothing moves from step to step */
.unit {
  position: relative;
  width: 62rem;
  margin: 6vh auto 2rem;
  box-shadow: 0 1.5rem 4rem rgba(0, 0, 0, 0.35);
}
.body {
  display: grid;
  grid-template-columns: 14rem minmax(0, 1fr);
  min-height: 35rem;
}
.aside {
  display: none;
}
@media (min-width: 1600px) {
  .unit {
    width: 84rem;
  }
  .body {
    grid-template-columns: 14rem minmax(0, 1fr) 22rem;
  }
  .aside {
    display: grid;
    align-items: center;
    padding: 1.5rem;
    background: var(--color-surface-2);
    border-left: 1px solid var(--color-line);
  }
}
.rail {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  padding: 1rem 0 0.8rem;
  background: var(--color-surface-2);
  border-right: 1px solid var(--color-line);
}
.rail > div {
  padding: 0 1rem;
}
.pane {
  display: flex;
  flex-direction: column;
}
.pane > .content {
  flex: 1;
}
.steps li {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  height: 2.9rem;
  padding: 0 1rem;
  color: var(--color-fg-muted);
}
.steps [aria-current] {
  font-weight: 600;
  color: var(--color-fg-strong);
  background: var(--color-surface);
  box-shadow: inset 3px 0 var(--color-header-bar);
}
.dot {
  display: grid;
  place-items: center;
  flex: none;
  width: 1.6rem;
  height: 1.6rem;
  font-size: 0.8rem;
  border: 1px solid var(--color-line-strong);
  border-radius: 50%;
}
.steps [aria-current] .dot {
  color: var(--color-on-action);
  background: var(--color-action);
  border-color: var(--color-action);
}
.past .dot {
  color: var(--color-ok);
  border-color: currentColor;
}
.content {
  display: grid;
  gap: 1.1rem;
  align-content: start;
  padding: 1.4rem 1.5rem;
}
form .content {
  padding-bottom: 0.4rem;
}
h1 {
  font-size: 1.6rem;
  font-weight: 600;
  line-height: 1.25;
  color: var(--color-fg-strong);
}
h1:focus {
  outline: none; /* the focus is there for the reader of the screen; nothing can be pressed */
}
.about {
  margin-top: -0.7rem;
  color: var(--color-fg-muted);
}
label:not(.check) {
  display: block;
  margin-bottom: 0.3rem;
  font-weight: 600;
}
.check {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  font-weight: 600;
}
.check + p {
  margin-left: 1.65rem;
}
.code {
  width: 100%;
  height: 3.4rem;
  font-family: var(--font-mono);
  font-size: 1.6rem;
  letter-spacing: 0.25em;
  text-align: center;
  text-transform: uppercase;
}
.note {
  display: flex;
  gap: 0.6rem;
  padding: 0.6rem 0.8rem;
  background: var(--color-warn-soft);
  border: 1px solid var(--color-warn);
  border-radius: var(--radius);
}
.note + .about {
  margin-top: 0;
}
.note.err {
  background: var(--color-err-soft);
  border-color: var(--color-err);
}
.review {
  display: grid;
  grid-template-columns: 14rem 1fr auto;
}
.review > * {
  padding: 0.38rem 0;
  border-bottom: 1px solid var(--color-line);
}
.review dt {
  color: var(--color-fg-muted);
}
.review dd {
  font-weight: 600;
  overflow-wrap: anywhere;
}
.foot {
  display: flex;
  gap: 0.5rem;
  padding: 0.8rem 1.5rem;
  background: var(--color-surface-2);
  border-top: 1px solid var(--color-line);
}
.ahead-enter-active,
.ahead-leave-active,
.behind-enter-active,
.behind-leave-active {
  transition:
    opacity 0.1s ease,
    transform 0.1s ease;
}
.ahead-enter-from,
.behind-leave-to {
  opacity: 0;
  transform: translateX(1.5rem);
}
.ahead-leave-to,
.behind-enter-from {
  opacity: 0;
  transform: translateX(-1.5rem);
}
</style>
