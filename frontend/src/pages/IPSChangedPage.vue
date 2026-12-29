<script setup>
// The rules with an action of their own.
import { computed, ref, watch } from 'vue'
import { Pencil, Plus, Trash2, TriangleAlert } from 'lucide-vue-next'
import { api, byId, canChange } from '../api'
import { t } from '../i18n'
import { actions, groups, setChange } from '../ips'
import { useList } from '../list'
import { toast, toastError } from '../toast'
import IPSRuleDialog from '../dialogs/IPSRuleDialog.vue'
import ActionsMenu from '../components/ActionsMenu.vue'
import ListTools from '../components/ListTools.vue'
import SortHead from '../components/SortHead.vue'

const changed = computed(() => byId('ips').data.changed || [])
const rules = ref(null) // of the set, by number
watch(
  changed,
  async (all) => {
    if (!all.length) return
    try {
      const list = await api('GET', '/ips/rules?search=' + all.map((c) => c.sid).join())
      rules.value = Object.fromEntries(list.map((r) => [r.sid, r]))
    } catch (e) {
      toastError(e)
    }
  },
  { immediate: true },
)
const list = useList(
  computed(() =>
    changed.value.map((c) => {
      const rule = rules.value?.[c.sid]
      const group = rule ? t(groups[rule.group][0]) : ''
      return {
        id: c.sid,
        c,
        group,
        rule,
        sort: { sid: c.sid, message: rule?.message, group, action: t(actions[c.action]) },
        text: `${c.sid} ${rule?.message || ''} ${group}`.toLowerCase(),
      }
    }),
  ),
)
const editing = ref(null)
const idle = (r) => r.rule && byId('ips').data.groups[r.rule.group] === 'off'
const remove = (c) => setChange(c.sid, '').then(() => toast(t('The rule {n} follows its group again', { n: c.sid })), toastError)
const menu = (c) =>
  canChange()
    ? [
        { label: t('Edit'), icon: Pencil, run: () => (editing.value = { sid: c.sid }) },
        { label: t('Delete'), icon: Trash2, danger: true, run: () => remove(c) },
      ]
    : []
</script>

<template>
  <section class="section fill">
    <p class="border-b border-line px-3 py-2 text-fg-muted">
      {{ t('A rule here does what it says and not what its group says. It does nothing while its group is off.') }}
    </p>
    <ListTools :list="list">
      <button v-if="canChange()" type="button" class="btn btn-icon" @click="editing = {}">
        <Plus class="tone-add size-4" />{{ t('Change a rule') }}…
      </button>
    </ListTools>
    <div class="scroller">
      <table class="list">
        <thead>
          <tr>
            <th class="w-36">{{ t('Actions') }}</th>
            <SortHead :list="list" by="sid" class="w-32">{{ t('Rule') }}</SortHead>
            <SortHead :list="list" by="message">{{ t('Message') }}</SortHead>
            <SortHead :list="list" by="group">{{ t('Group') }}</SortHead>
            <SortHead :list="list" by="action">{{ t('Action') }}</SortHead>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in list.shown.value" :key="r.id">
            <td><ActionsMenu :of="String(r.id)" :actions="menu(r.c)" /></td>
            <td class="font-semibold">{{ r.id }}</td>
            <td class="wrap-anywhere">
              {{ r.rule?.message }}
              <span v-if="rules && !r.rule" class="text-warn">{{ t('The set has no rule with this number.') }}</span>
            </td>
            <td>{{ r.group }}</td>
            <td>
              {{ t(actions[r.c.action]) }}
              <div v-if="idle(r)" class="flex gap-1 text-warn">
                <TriangleAlert class="mt-0.5 size-4 flex-none" aria-hidden="true" />{{ t('It does nothing: its group is off.') }}
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="!list.found.value.length" class="p-3 text-fg-muted">
      {{ changed.length ? t('Nothing found.') : t('There is nothing here yet.') }}
    </p>
    <IPSRuleDialog v-if="editing" :sid="editing.sid" @close="editing = null" />
  </section>
</template>
