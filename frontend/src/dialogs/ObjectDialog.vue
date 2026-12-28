<script setup>
// Creates or edits one object, with the fields of its kind. A refusal of the server stays on its field.
import { computed, reactive, ref, useId, useTemplateRef } from 'vue'
import { Check, ChevronRight } from 'lucide-vue-next'
import { api, byId, config, loadConfig } from '../api'
import { t } from '../i18n'
import { clean, kinds, labelOf, toForm } from '../kinds'
import { put } from '../assets'
import { toast } from '../toast'
import FormField from '../components/FormField.vue'
import ObjectList from '../components/ObjectList.vue'
import BaseDialog from './BaseDialog.vue'

const props = defineProps({ object: Object, choices: Array, beside: Boolean })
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
const typed = () => JSON.stringify([form, data])
const before = typed()
const dirty = () => typed() !== before

// what is seldom needed is folded, unless it has a value or a refusal
const main = computed(() => fields.value.filter((f) => !f.section))
const sections = computed(() => [...new Set(fields.value.map((f) => f.section).filter(Boolean))])
const inside = (name) => fields.value.filter((f) => f.section === name)
const full = (v) => v != null && v !== '' && v !== false && v.length !== 0
const opened = reactive(Object.fromEntries(sections.value.map((name) => [name, inside(name).some((f) => full(data[f.key]))])))
const issues = ref([])
const error = ref('')
const busy = ref(false)
const dialog = useTemplateRef('dialog')

const own = (i) => !i.object || !editing || i.object === props.object.id
const issue = (key) => issues.value.find((i) => i.field === key && own(i))?.message
// the server names "ipv4" as a whole: its message goes to the address, or to the mode when that is all there is
function fieldIssue(f) {
  const top = f.key.split('.')[0]
  const together = fields.value.filter((x) => x.key.split('.')[0] === top)
  return f === (together[1] || f) ? issue(top) : undefined
}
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
    toast(t('{name} was saved', { name: labelOf({ ...byId(id), id, kind: form.kind }) }))
    dialog.value.close()
  } catch (e) {
    issues.value = e.issues || []
    for (const name of sections.value) opened[name] ||= inside(name).some((f) => issue(f.key.split('.')[0]))
    if (!issues.value.length) error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog
    ref="dialog"
    :title="title"
    :size="browsing && listed ? 'w-[51rem]' : 'w-[36rem]'"
    :beside="beside"
    :dirty="dirty"
    @close="emit('close')"
  >
    <div class="flex min-h-0 flex-1">
      <div v-if="browsing && listed" class="relative w-[15rem] flex-none border-r border-line bg-surface-2">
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
        class="form grid min-h-[30rem] min-w-0 flex-1 content-start grid-cols-[10rem_minmax(0,1fr)] items-start gap-x-3 gap-y-2.5 p-4"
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
        <template v-for="f in main" :key="form.kind + f.key">
          <label :for="uid + f.key" class="lbl">{{ t(f.label) }}</label>
          <FormField
            v-model="data[f.key]"
            :field="f"
            :form="data"
            :self="object.id"
            :input-id="uid + f.key"
            :issue="fieldIssue(f)"
            :current="browsing && current === f.key"
            @browse="browse(f)"
            @current="browsing && (current = f.key)"
          />
        </template>
        <label :for="uid + 'comment'" class="lbl">{{ t('Comment') }}</label>
        <div>
          <input :id="uid + 'comment'" v-model="form.comment" class="field w-full" :aria-invalid="!!issue('comment')" />
          <p v-if="issue('comment')" class="text-err">{{ issue('comment') }}</p>
        </div>
        <template v-for="name in sections" :key="name">
          <button type="button" class="fold col-span-2" :aria-expanded="opened[name]" @click="opened[name] = !opened[name]">
            <ChevronRight class="menu-arrow size-4" aria-hidden="true" />{{ t(name) }}
          </button>
          <template v-if="opened[name]">
            <template v-for="f in inside(name)" :key="form.kind + f.key">
              <label :for="uid + f.key" class="lbl">{{ t(f.label) }}</label>
              <FormField
                v-model="data[f.key]"
                :field="f"
                :form="data"
                :self="object.id"
                :input-id="uid + f.key"
                :issue="fieldIssue(f)"
                :current="browsing && current === f.key"
                @browse="browse(f)"
                @current="browsing && (current = f.key)"
              />
            </template>
          </template>
        </template>
        <div class="col-span-2" role="alert">
          <p v-if="error" class="text-err">{{ error }}</p>
          <p v-for="i in elsewhere" :key="i.object + i.field + i.message" class="text-err">
            <b v-if="i.name">{{ i.name }}: </b>{{ i.message }}
          </p>
        </div>
        <div class="form-foot col-span-2">
          <button type="submit" class="btn btn-main btn-icon" :disabled="busy"><Check class="size-4" />{{ t('Save') }}</button>
          <button type="button" class="btn" @click="dialog.leave()">{{ t('Cancel') }}</button>
        </div>
      </form>
    </div>
  </BaseDialog>
</template>
