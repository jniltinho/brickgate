<script setup>
// Gives one rule another action than that of its group. The rule is found by its number while it is typed.
import { computed, ref, watch } from 'vue'
import { api } from '../api'
import { t } from '../i18n'
import { actions, changeOf, groups, setChange } from '../ips'
import { toast } from '../toast'
import ConfirmDialog from './ConfirmDialog.vue'

const props = defineProps({ sid: Number }) // of the rule; without one it is asked for
const emit = defineEmits(['close'])
const sid = ref(props.sid || '')
const action = ref((props.sid && changeOf(props.sid)?.action) || 'off')
const rule = ref(null) // undefined: there is none
const number = computed(() => (/^\d+$/.test(sid.value) ? Number(sid.value) : 0))
let timer
watch(
  number,
  (n) => {
    clearTimeout(timer)
    rule.value = null
    if (!n) return
    timer = setTimeout(
      async () => {
        const list = await api('GET', '/ips/rules?search=' + n).catch(() => null)
        if (list && n === number.value) rule.value = list[0]
      },
      props.sid ? 0 : 300,
    )
  },
  { immediate: true },
)
async function act() {
  if (!number.value) throw new Error(t('Type the number of the rule.'))
  const list = await api('GET', '/ips/rules?search=' + number.value)
  if (!list.length && !props.sid) throw new Error(t('The set has no rule with this number.'))
  await setChange(number.value, action.value)
  toast(t('The rule {n} was changed', { n: number.value }))
}
</script>

<template>
  <ConfirmDialog
    :title="sid && props.sid ? t('Change the rule {n}', { n: sid }) : t('Change a rule')"
    :confirm="t('Save')"
    :action="act"
    @close="emit('close')"
  >
    <div v-if="!props.sid" class="grid grid-cols-[10rem_minmax(0,1fr)] gap-x-4">
      <label for="ips-sid" class="lbl">{{ t('Number of the rule') }}</label>
      <input id="ips-sid" v-model.trim="sid" class="field w-40" inputmode="numeric" maxlength="10" data-first />
    </div>
    <p v-if="rule" class="grid grid-cols-[10rem_minmax(0,1fr)] gap-x-4">
      <span>{{ t(groups[rule.group][0]) }}</span><b class="wrap-anywhere">{{ rule.message }}</b>
    </p>
    <p v-else-if="rule === undefined" class="text-warn">{{ t('The set has no rule with this number.') }}</p>
    <div class="grid grid-cols-[10rem_minmax(0,1fr)] gap-x-4">
      <label for="ips-action" class="lbl">{{ t('Action') }}</label>
      <select id="ips-action" v-model="action" class="field w-40">
        <option v-for="(label, a) in actions" :key="a" :value="a">{{ t(label) }}</option>
      </select>
    </div>
  </ConfirmDialog>
</template>
