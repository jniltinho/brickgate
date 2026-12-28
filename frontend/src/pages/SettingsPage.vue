<script setup>
// The form of a settings object, which exists once.
import { computed, reactive, ref, useId } from 'vue'
import { Check } from 'lucide-vue-next'
import { api, byId, canChange, loadConfig } from '../api'
import { t } from '../i18n'
import { clean, kinds, toForm } from '../kinds'
import { toast } from '../toast'
import { useVPN } from '../vpn'
import { put } from '../assets'
import FormField from '../components/FormField.vue'
import ObjectList from '../components/ObjectList.vue'
import VPNState from '../components/VPNState.vue'

const props = defineProps({ kind: String })
if (props.kind === 'vpn') useVPN()
const uid = useId() + '-'
const data = reactive({})
const read = () => Object.assign(data, JSON.parse(JSON.stringify(toForm(props.kind, byId(props.kind).data))))
read()
const fields = computed(() => kinds[props.kind].fields.filter((f) => !f.when || f.when(data)))
const browsing = ref('')
const listed = computed(() => fields.value.find((f) => f.key === browsing.value))
const issues = ref([])
const error = ref('')
const busy = ref(false)
const issue = (key) => issues.value.find((i) => i.field === key && i.object === props.kind)?.message
const elsewhere = computed(() => issues.value.filter((i) => i.object !== props.kind || !fields.value.some((f) => f.key === i.field)))

async function save() {
  busy.value = true
  issues.value = []
  error.value = ''
  try {
    const o = byId(props.kind)
    const rest = { ...o.data } // what the form does not show stays
    for (const f of kinds[props.kind].fields) delete rest[f.key]
    await api('PUT', `/objects/${o.id}`, {
      kind: o.kind,
      name: o.name,
      comment: o.comment,
      version: o.version,
      data: { ...rest, ...clean(props.kind, data) },
    })
    await loadConfig()
    read()
    toast(t('{name} was saved', { name: t(kinds[props.kind].label) }))
  } catch (e) {
    issues.value = e.issues || []
    if (!issues.value.length) error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="section max-w-4xl">
    <Teleport to="#panel">
      <ObjectList
        v-if="listed"
        class="w-[17rem] border-r border-line bg-surface-2"
        :field="listed"
        :self="kind"
        :form="data"
        @pick="data[listed.key] = put(listed, data[listed.key], $event)"
        @close="browsing = ''"
      />
    </Teleport>
    <VPNState v-if="kind === 'vpn'" />
    <form class="grid grid-cols-[14rem_1fr] items-start gap-x-4 gap-y-3 p-4" novalidate @submit.prevent="save">
      <template v-for="f in fields" :key="f.key">
        <label :for="uid + f.key" class="lbl">{{ t(f.label) }}</label>
        <FormField
          v-model="data[f.key]"
          :field="f"
          :form="data"
          :self="kind"
          :input-id="uid + f.key"
          :issue="issue(f.key)"
          :current="browsing === f.key"
          @browse="browsing = browsing === f.key ? '' : f.key"
          @current="browsing && (browsing = f.key)"
        />
      </template>
      <div v-if="error || elsewhere.length" class="col-span-2" role="alert">
        <p v-if="error" class="text-err">{{ error }}</p>
        <p v-for="i in elsewhere" :key="i.object + i.field + i.message" class="text-err">
          <b v-if="i.name">{{ i.name }}: </b>{{ i.message }}
        </p>
      </div>
      <div v-if="canChange()" class="col-start-2">
        <button type="submit" class="btn btn-main btn-icon" :disabled="busy"><Check class="size-4" />{{ t('Save') }}</button>
      </div>
    </form>
  </section>
</template>
