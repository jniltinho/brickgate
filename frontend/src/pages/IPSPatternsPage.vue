<script setup>
// The groups of rules, and what is done with what each one recognises.
import { reactive, ref } from 'vue'
import { byId, canChange } from '../api'
import { t } from '../i18n'
import { actions, groups, ips, loadIPS, saveIPS } from '../ips'
import { number } from '../links'
import { toast, toastError } from '../toast'
import { every } from '../usage'
import BusyIcon from '../components/BusyIcon.vue'

every(5000, loadIPS)
const chosen = reactive({ ...byId('ips').data.groups })
const busy = ref(false)
async function save() {
  busy.value = true
  try {
    await saveIPS((d) => (d.groups = { ...chosen }))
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
              <select v-model="chosen[key]" class="field w-full" :disabled="!canChange()" :aria-label="t(g[0])">
                <option v-for="(label, a) in actions" :key="a" :value="a">{{ t(label) }}</option>
              </select>
            </td>
          </tr>
        </tbody>
      </table>
      <footer v-if="canChange()" class="setfoot">
        <button type="submit" class="btn btn-main btn-icon" :disabled="busy"><BusyIcon :busy="busy" />{{ t('Apply') }}</button>
      </footer>
    </form>
  </section>
</template>
