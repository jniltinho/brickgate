<script setup>
// Some fields of a settings object, which exists once: applied alone, so what was typed in another box stays there.
import { computed, reactive, ref, useId, watch } from 'vue'
import { api, byId, canChange, loadConfig } from '../api'
import { t } from '../i18n'
import { clean, kinds, toForm } from '../kinds'
import { loadShell, shell } from '../shell'
import { toast } from '../toast'
import { put } from '../assets'
import BusyIcon from './BusyIcon.vue'
import FormField from './FormField.vue'
import ObjectList from './ObjectList.vue'

const props = defineProps({ box: Object, browsing: String })
const emit = defineEmits(['browse'])
const kind = props.box.kind
const own = kinds[kind].fields.filter((f) => !props.box.fields || props.box.fields.includes(f.key))
const title = t(props.box.label || kinds[kind].label)
const uid = useId()
const data = reactive({})
const read = () => {
  const all = JSON.parse(JSON.stringify(toForm(kind, byId(kind).data)))
  for (const f of own) data[f.key] = all[f.key]
}
read()
if (kind === 'shell')
  watch(
    () => data.root,
    (now, was) => now && !was && ((data.passwords = shell.passwords), (data.keys = shell.keys || !shell.passwords)),
    { flush: 'sync' }, // from what the machine does now; not when the form is read again
  )
const fields = computed(() => own.filter((f) => !f.when || f.when(data)))
const listed = computed(() => props.browsing?.startsWith(uid + '/') && fields.value.find((f) => uid + '/' + f.key === props.browsing))
const issues = ref([])
const error = ref('')
const busy = ref(false)
const issue = (key) => issues.value.find((i) => i.field === key && i.object === kind)?.message
const elsewhere = computed(() => issues.value.filter((i) => i.object !== kind || !fields.value.some((f) => f.key === i.field)))

async function save() {
  busy.value = true
  issues.value = []
  error.value = ''
  try {
    const o = byId(kind)
    const rest = { ...o.data } // what this box does not show stays
    for (const f of own) delete rest[f.key]
    const typed = clean(kind, data)
    await api('PUT', `/objects/${o.id}`, {
      kind: o.kind,
      name: o.name,
      comment: o.comment,
      version: o.version,
      data: { ...rest, ...typed },
    })
    await loadConfig()
    read()
    toast(t('{name} was saved', { name: title }))
    if (kind === 'shell') loadShell()
  } catch (e) {
    issues.value = e.issues || []
    if (!issues.value.length) error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="section" :aria-label="title">
    <Teleport to="#panel">
      <ObjectList
        v-if="listed"
        class="w-[17rem] border-r border-line bg-surface-2"
        :field="listed"
        :self="kind"
        :form="data"
        @pick="data[listed.key] = put(listed, data[listed.key], $event)"
        @close="emit('browse', '')"
      />
    </Teleport>
    <h2 class="section-title">{{ title }}</h2>
    <slot />
    <form class="setbox" :class="{ wide: !box.about }" novalidate @submit.prevent="save">
      <div class="setform">
        <template v-for="f in fields" :key="f.key">
          <label v-if="f.type !== 'themes'" :for="uid + f.key" class="lbl">{{ t(f.label) }}</label>
          <FormField
            v-model="data[f.key]"
            :class="{ 'col-span-2': f.type === 'themes' }"
            :field="f"
            :form="data"
            :self="kind"
            :input-id="uid + f.key"
            :issue="issue(f.key)"
            :current="listed === f"
            @browse="emit('browse', listed === f ? '' : uid + '/' + f.key)"
            @current="browsing && emit('browse', uid + '/' + f.key)"
          />
        </template>
        <div v-if="error || elsewhere.length" class="col-span-2" role="alert">
          <p v-if="error" class="text-err">{{ error }}</p>
          <p v-for="i in elsewhere" :key="i.object + i.field + i.message" class="text-err">
            <b v-if="i.name">{{ i.name }}: </b>{{ i.message }}
          </p>
        </div>
      </div>
      <p v-if="box.about" class="setabout">{{ t(box.about) }}</p>
      <footer v-if="canChange()" class="setfoot">
        <button type="submit" class="btn btn-main btn-icon" :disabled="busy"><BusyIcon :busy="busy" />{{ t('Apply') }}</button>
      </footer>
    </form>
  </section>
</template>
