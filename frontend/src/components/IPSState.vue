<script setup>
// How the intrusion prevention is: off, running, or why it does not run and what to do.
import { computed, ref } from 'vue'
import { canChange } from '../api'
import { serverText, t, when } from '../i18n'
import { askIPS, groups, ips } from '../ips'
import { number } from '../links'
import { toast, toastError } from '../toast'
import BusyIcon from './BusyIcon.vue'

const states = {
  off: ['bg-fg-muted', 'Intrusion prevention is off'],
  missing: ['bg-err', 'brickgate-snort is not installed'],
  no_rules: ['bg-warn', 'It waits for the rules'],
  starting: ['bg-warn', 'It is starting'],
  active: ['bg-ok', 'The traffic is inspected'],
  failed: ['bg-err', 'Intrusion prevention does not run'],
  abandoned: ['bg-err', 'It failed too often, and waits for you to try again'],
}
const state = computed(() => (ips.known ? states[ips.state] || states.failed : ['bg-line', 'Loading…']))
const time = (x) => (x && !x.startsWith('0001') ? Date.parse(x) : 0)
const left = computed(() => Object.entries(ips.rules?.left || {}).sort((a, b) => b[1] - a[1]))
const sum = (o) => Object.values(o || {}).reduce((a, b) => a + b, 0)
const old = computed(() => time(ips.rules?.fetched) && Date.now() - time(ips.rules.fetched) > 7 * 86400e3)
const busy = ref('')
async function ask(path, done) {
  busy.value = path
  try {
    await askIPS(path)
    toast(done)
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = ''
  }
}
</script>

<template>
  <section class="section relative" :aria-label="t('State')">
    <div class="py-3 pr-3 pl-5">
      <span class="absolute inset-y-0 left-0 w-1.5" :class="state[0]" aria-hidden="true" />
      <p class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <b class="text-lg text-fg-strong">{{ t(state[1]) }}</b>
        <span v-if="ips.version" class="text-fg-muted">Snort {{ ips.version }}</span>
        <span v-if="ips.problem" class="text-err">{{ serverText(ips.problem) }}</span>
        <button
          v-if="ips.state === 'abandoned' && canChange()"
          type="button"
          class="btn btn-icon"
          :disabled="!!busy"
          @click="ask('retry', t('It is starting'))"
        >
          <BusyIcon :busy="busy === 'retry'" />{{ t('Try again') }}
        </button>
      </p>
      <p class="mt-0.5 text-fg-muted">
        {{
          t(
            'Compares the traffic that the firewall rules allow with the patterns of known attacks, warns, and blocks where you say so. The machine should have 4 processors and 4 GB of memory.',
          )
        }}
      </p>
      <p v-if="ips.stopped" class="mt-1 font-semibold text-err">
        {{ t('The traffic of the protected networks is stopped until it works.') }}
      </p>
      <template v-if="ips.state === 'missing'">
        <p class="mt-1">
          {{
            t(
              'The inspection is done by Snort, a program of its own that BrickGate builds and does not install by itself. An administrator installs it on the machine, and it starts by itself after that:',
            )
          }}
        </p>
        <pre class="mt-1 rounded-(--radius) border border-line bg-field px-2 py-1.5 wrap-anywhere whitespace-pre-wrap select-all">
apt update && apt install brickgate-snort</pre>
      </template>
      <dl v-if="ips.known && !['off', 'missing'].includes(ips.state)" class="facts mt-2">
        <dt>{{ t('Rules') }}</dt>
        <dd>
          <template v-if="time(ips.rules.fetched)">
            {{
              t(
                ips.rules.source === 'account'
                  ? 'Rules of your account at snort.org, fetched {when}'
                  : 'Community rules of snort.org, fetched {when}',
                {
                  when: when(time(ips.rules.fetched)),
                },
              )
            }}
            <span v-if="time(ips.rules.dated)" class="text-fg-muted">
              ({{ t('packed by snort.org on {when}', { when: when(time(ips.rules.dated)) }) }})
            </span>
            <span v-if="old" class="text-warn">{{ t('They are more than 7 days old.') }}</span>
          </template>
          <template v-else>{{ t('None yet') }}</template>
          <button
            v-if="canChange()"
            type="button"
            class="linkbtn ml-2"
            :disabled="!!busy"
            @click="ask('rules/fetch', t('The rules were fetched'))"
          >
            {{ busy === 'rules/fetch' ? t('Fetching…') : t('Fetch now') }}
          </button>
          <div v-if="ips.fetch_problem" class="text-err">
            {{ t('Not fetched since {when}:', { when: when(time(ips.fetch_failed)) }) }} {{ serverText(ips.fetch_problem) }}
          </div>
        </dd>
        <template v-if="ips.held">
          <dt>{{ t('New rules') }}</dt>
          <dd class="text-warn">
            {{ t('A new set has only {n} rules, and waits for you.', { n: number(ips.held.total) }) }}
            <button
              v-if="canChange()"
              type="button"
              class="btn ml-2"
              :disabled="!!busy"
              @click="ask('rules/accept', t('The new rules were accepted'))"
            >
              {{ t('Use it') }}
            </button>
          </dd>
        </template>
        <dt>{{ t('In use') }}</dt>
        <dd>
          {{ t('{n} of {total} rules', { n: number(sum(ips.used)), total: number(ips.rules.total) }) }}
          <span v-if="sum(ips.used)" class="text-fg-muted">
            ({{
              Object.keys(groups)
                .filter((g) => ips.used[g])
                .map((g) => `${t(groups[g][0])}: ${number(ips.used[g])}`)
                .join(', ')
            }})
          </span>
        </dd>
        <template v-if="left.length || ips.waiting">
          <dt>{{ t('Left out') }}</dt>
          <dd>
            <div v-for="[why, n] in left" :key="why">{{ number(n) }}: {{ serverText(why) }}</div>
            <div v-if="ips.waiting">{{ number(ips.waiting) }}: {{ t('they need another rule that is off') }}</div>
          </dd>
        </template>
        <template v-if="time(ips.full)">
          <dt>{{ t('Overload') }}</dt>
          <dd class="text-warn">
            {{
              t('{when}: there was more traffic than it could read, and {n} packets were lost.', {
                when: when(time(ips.full)),
                n: number(ips.dropped || 0),
              })
            }}
          </dd>
        </template>
        <template v-if="ips.lost">
          <dt>{{ t('Events') }}</dt>
          <dd class="text-warn">{{ t('{n} events were thrown away.', { n: number(ips.lost) }) }}</dd>
        </template>
        <template v-if="ips.newer">
          <dt>{{ t('New version') }}</dt>
          <dd>Snort {{ ips.newer }} <RouterLink to="/management/updates" class="linkbtn">{{ t('System updates') }}</RouterLink></dd>
        </template>
      </dl>
    </div>
  </section>
</template>

<style scoped>
.facts {
  display: grid;
  grid-template-columns: 9rem minmax(0, 1fr);
  gap: 0.25rem 1rem;
}
.facts dt {
  color: var(--color-fg-muted);
}
</style>
