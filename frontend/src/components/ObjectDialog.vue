<script setup>
// Creates or edits one object, with the fields of its kind. A refusal of the server stays on its field.
import { computed, onMounted, reactive, ref, useId, useTemplateRef } from 'vue'
import { api, config, loadConfig } from '../api'
import { t } from '../i18n'
import { clean, kinds, labelOf, toForm } from '../kinds'
import { put } from '../assets'
import AddressesField from './AddressesField.vue'
import ObjectList from './ObjectList.vue'
import RefField from './RefField.vue'

const props = defineProps({ object: Object, choices: Array })
const emit = defineEmits(['close', 'saved'])
const form = reactive({ kind: props.object.kind, name: props.object.name || '', comment: props.object.comment || '' })
const data = reactive(JSON.parse(JSON.stringify(toForm(form.kind, props.object.data))))
const editing = !!props.object.id
const uid = useId() + '-' // a second dialog may open over this one
const fields = computed(() => kinds[form.kind].fields.filter((f) => !f.when || f.when(data)))
// the field that the list of objects serves; a form made of references opens with it
const isRef = (f) => f.type === 'ref' || f.type === 'refs'
const current = ref(fields.value.find((f) => isRef(f) && f.of !== 'interface')?.key)
const listed = computed(() => fields.value.find((f) => f.key === current.value && isRef(f)))
const browsing = ref(!!listed.value)
function browse(f) {
  browsing.value = !browsing.value || current.value !== f.key
  current.value = f.key
}
const issues = ref([])
const error = ref('')
const busy = ref(false)
const dialog = useTemplateRef('dialog')
onMounted(() => {
  dialog.value.showModal()
  dialog.value.querySelector('form :is(input, select)').focus() // not the list, which comes before it
})

const own = (i) => !i.object || !editing || i.object === props.object.id
const issue = (key) => issues.value.find((i) => i.field === key && own(i))?.message
// the server names "ipv4" as a whole: its message goes to the address, or to the mode when that is all there is
function fieldIssue(f) {
  const top = f.key.split('.')[0]
  const together = fields.value.filter((x) => x.key.split('.')[0] === top)
  return f === (together[1] || f) ? issue(top) : undefined
}
const groups = computed(() => [
  ...new Set(
    config.objects
      .filter((o) => o.kind === form.kind)
      .map((o) => o.data.group)
      .filter(Boolean),
  ),
])
const title = computed(() => {
  if (editing) return t('Edit {name}', { name: labelOf(props.object) })
  return t(kinds[form.kind].create || 'New definition')
})
// what the form has no place for: a problem in another object, or in a field it does not show
const elsewhere = computed(() =>
  issues.value.filter((i) => !own(i) || !['name', 'comment', ...fields.value.map((f) => f.key.split('.')[0])].includes(i.field)),
)

function kindChanged() {
  for (const [k, v] of Object.entries(kinds[form.kind].defaults || {})) data[k] ||= v
  issues.value = []
}

async function save() {
  busy.value = true
  issues.value = []
  error.value = ''
  const body = { ...form, name: form.name.trim(), data: clean(form.kind, data) }
  if (editing && 'enabled' in props.object.data) body.data.enabled = props.object.data.enabled
  try {
    const { id } = editing
      ? await api('PUT', `/objects/${props.object.id}`, { ...body, version: props.object.version })
      : await api('POST', '/objects', body)
    await loadConfig()
    emit('saved', id)
    dialog.value.close()
  } catch (e) {
    issues.value = e.issues || []
    if (!issues.value.length) error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <dialog
    ref="dialog"
    class="section m-auto max-w-full text-fg"
    :class="browsing && listed ? 'w-[58rem]' : 'w-[40rem]'"
    :aria-labelledby="uid + 'title'"
    @close="emit('close')"
  >
    <h2 :id="uid + 'title'" class="section-title">{{ title }}</h2>
    <div class="flex">
      <div v-if="browsing && listed" class="relative w-[18rem] flex-none border-r border-line bg-surface-2">
        <ObjectList
          class="absolute inset-0"
          :field="listed"
          :self="object.id"
          :form="data"
          @pick="data[listed.key] = put(listed, data[listed.key], $event)"
          @close="browsing = false"
        />
      </div>
      <form
        class="grid min-h-[30rem] min-w-0 flex-1 content-start grid-cols-[11rem_1fr] items-start gap-x-3 gap-y-2.5 p-4"
        novalidate
        @submit.prevent="save"
      >
        <template v-if="!kinds[form.kind].nameless">
          <label :for="uid + 'name'" class="lbl">{{ t('Name') }}</label>
          <div>
            <input :id="uid + 'name'" v-model="form.name" class="field w-full" maxlength="100" :aria-invalid="!!issue('name')" />
            <p v-if="issue('name')" class="text-err">{{ issue('name') }}</p>
          </div>
        </template>
        <template v-if="choices.length > 1">
          <label :for="uid + 'kind'" class="lbl">{{ t('Type') }}</label>
          <select :id="uid + 'kind'" v-model="form.kind" class="field" :disabled="editing" @change="kindChanged">
            <option v-for="k in choices" :key="k" :value="k">{{ t(kinds[k].label) }}</option>
          </select>
        </template>
        <template v-for="f in fields" :key="form.kind + f.key">
          <label :for="uid + f.key" class="lbl">{{ t(f.label) }}</label>
          <div>
            <RefField
              v-if="isRef(f)"
              v-model="data[f.key]"
              :field="f"
              :self="object.id"
              :form="data"
              :current="browsing && current === f.key"
              @browse="browse(f)"
              @current="browsing && (current = f.key)"
              :input-id="uid + f.key"
              :invalid="!!fieldIssue(f)"
            />
            <select v-else-if="f.type === 'select'" :id="uid + f.key" v-model="data[f.key]" class="field w-full">
              <option v-for="[v, label] in f.options" :key="v" :value="v">{{ t(label) }}</option>
            </select>
            <AddressesField v-else-if="f.type === 'addresses'" v-model="data[f.key]" :input-id="uid + f.key" :invalid="!!fieldIssue(f)" />
            <label v-else-if="f.type === 'checkbox'" class="flex min-h-[1.9rem] items-center gap-2">
              <input :id="uid + f.key" v-model="data[f.key]" type="checkbox" class="size-4" />
              <span v-if="f.hint" class="text-fg-muted">{{ t(f.hint) }}</span>
            </label>
            <input
              v-else-if="f.type === 'list'"
              :id="uid + f.key"
              :value="(data[f.key] || []).join(', ')"
              class="field w-full"
              :aria-invalid="!!fieldIssue(f)"
              @change="data[f.key] = $event.target.value.split(/[\s,]+/).filter(Boolean)"
            />
            <input
              v-else
              :list="f.suggest && uid + 'groups'"
              :id="uid + f.key"
              v-model="data[f.key]"
              class="field w-full"
              :type="f.type"
              :placeholder="f.example"
              :aria-invalid="!!fieldIssue(f)"
            />
            <p v-if="fieldIssue(f)" class="text-err">{{ fieldIssue(f) }}</p>
            <p v-else-if="f.hint && f.type !== 'checkbox'" class="text-fg-muted">{{ t(f.hint) }}</p>
          </div>
        </template>
        <label :for="uid + 'comment'" class="lbl">{{ t('Comment') }}</label>
        <div>
          <input :id="uid + 'comment'" v-model="form.comment" class="field w-full" :aria-invalid="!!issue('comment')" />
          <p v-if="issue('comment')" class="text-err">{{ issue('comment') }}</p>
        </div>
        <datalist :id="uid + 'groups'"><option v-for="g in groups" :key="g" :value="g" /></datalist>
        <div class="col-span-2" role="alert">
          <p v-if="error" class="text-err">{{ error }}</p>
          <p v-for="i in elsewhere" :key="i.object + i.field + i.message" class="text-err">
            <b v-if="i.name">{{ i.name }}: </b>{{ i.message }}
          </p>
        </div>
        <div class="col-span-2 flex justify-end gap-2">
          <button type="submit" class="btn btn-main" :disabled="busy">{{ t('Save') }}</button>
          <button type="button" class="btn" @click="dialog.close()">{{ t('Cancel') }}</button>
        </div>
      </form>
    </div>
  </dialog>
</template>
