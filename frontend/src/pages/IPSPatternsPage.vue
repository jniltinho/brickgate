<script setup>
// The groups of rules, and what is done with what each one recognises.
import { reactive, ref } from 'vue'
import { byId, canChange } from '../api'
import { t, when } from '../i18n'
import { actions, groups, ips, loadIPS, saveIPS } from '../ips'
import { number } from '../links'
import { toast, toastError } from '../toast'
import { every } from '../usage'
import BusyIcon from '../components/BusyIcon.vue'
import ToggleSwitch from '../components/ToggleSwitch.vue'
import UsageBar from '../components/UsageBar.vue'

every(5000, loadIPS)
const chosen = reactive({ ...byId('ips').data.groups })
const usual = 21
const by = reactive({ itself: !!byId('ips').data.block_after, days: byId('ips').data.block_after || usual })
const quiet = (key) => ips.quiet?.find((q) => q.group === key)
const after = () => byId('ips').data.block_after
const days = (q) => Math.floor(q.seconds / 86400)
const busy = ref(false)
async function save() {
  busy.value = true
  try {
    await saveIPS((d) => {
      d.groups = { ...chosen }
      d.block_after = by.itself ? Number(by.days) : 0
    })
    loadIPS()
    toast(t('The attack patterns were saved'))
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="section max-w-5xl" :aria-label="t('Attack patterns')">
    <p class="border-b border-line px-3 py-2 text-fg-muted">
      {{
        t('Leave a group on Only warn for some weeks and look at the events before you let it block: a false alarm that blocks stops work.')
      }}
    </p>
    <form @submit.prevent="save">
      <table class="list">
        <thead>
          <tr>
            <th>{{ t('Group') }}</th>
            <th class="w-40">{{ t('Rules in use') }}</th>
            <th class="w-48">{{ t('Without an alarm') }}</th>
            <th class="w-44">{{ t('Action') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(g, key) in groups" :key="key">
            <td>
              <b>{{ t(g[0]) }}</b>
              <div class="text-fg-muted">{{ t(g[1]) }}</div>
            </td>
            <td>{{ ips.known ? number(ips.used?.[key] || 0) : '' }}</td>
            <td>
              <template v-if="quiet(key)?.blocked">{{ t('blocks by itself since {when}', { when: when(quiet(key).blocked) }) }}</template>
              <template v-else-if="quiet(key)">
                <UsageBar v-if="after()" :part="quiet(key).seconds / 86400 / after()">
                  {{ t('{n} of {all} days', { n: days(quiet(key)), all: after() }) }}
                </UsageBar>
                <template v-else>{{ days(quiet(key)) === 1 ? t('1 day') : t('{n} days', { n: days(quiet(key)) }) }}</template>
              </template>
              <span v-else class="text-fg-muted">–</span>
            </td>
            <td>
              <select v-model="chosen[key]" class="field w-full" :disabled="!canChange()" :aria-label="t(g[0])">
                <option v-for="(label, a) in actions" :key="a" :value="a">{{ t(label) }}</option>
              </select>
            </td>
          </tr>
        </tbody>
      </table>
      <div class="setform border-t border-line">
        <label for="by-itself" class="lbl">{{ t('Block by itself') }}</label>
        <div>
          <ToggleSwitch
            id="by-itself"
            :on="by.itself"
            :label="t('Block by itself')"
            :disabled="!canChange()"
            @click="by.itself = !by.itself"
          />
          <p class="text-fg-muted">
            {{
              t(
                'A group that only warns begins to block when it had no alarm for so many days. Each alarm begins the count again, so a group with false alarms waits until you make an exception or change the rule.',
              )
            }}
          </p>
        </div>
        <template v-if="by.itself">
          <label for="by-days" class="lbl">{{ t('Days without an alarm') }}</label>
          <div>
            <input id="by-days" v-model="by.days" type="number" min="7" max="90" class="field w-32" :disabled="!canChange()" />
            <p class="text-fg-muted">{{ t('From 7 to 90. Only time in which the traffic was inspected counts') }}</p>
          </div>
        </template>
      </div>
      <footer v-if="canChange()" class="setfoot">
        <button type="submit" class="btn btn-main btn-icon" :disabled="busy"><BusyIcon :busy="busy" />{{ t('Apply') }}</button>
      </footer>
    </form>
  </section>
</template>
