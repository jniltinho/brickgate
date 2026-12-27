<script setup>
// Creates or edits one object, with the fields of its kind. A refusal of the server stays on its field.
import { computed, onMounted, reactive, ref, useTemplateRef } from 'vue'
import { api, loadConfig } from '../api'
import { t } from '../i18n'
import { clean, kinds } from '../kinds'
import RefField from './RefField.vue'

const props = defineProps({ object: Object, choices: Array })
const emit = defineEmits(['close'])
const form = reactive({ kind: props.object.kind, name: props.object.name || '', comment: props.object.comment || '' })
const data = reactive(structuredClone(JSON.parse(JSON.stringify(props.object.data || {}))))
if (form.kind === 'service') data.protocol ||= 'tcp'
const editing = !!props.object.id
const fields = computed(() => kinds[form.kind].fields.filter((f) => !f.when || f.when(data)))
const issues = ref([])
const error = ref('')
const busy = ref(false)
const dialog = useTemplateRef('dialog')
onMounted(() => dialog.value.showModal())

const own = (i) => !i.object || !editing || i.object === props.object.id
const issue = (key) => issues.value.find((i) => i.field === key && own(i))?.message
// what the form has no place for: a problem in another object, or in a field it does not show
const elsewhere = computed(() =>
  issues.value.filter((i) => !own(i) || !['name', 'comment', ...fields.value.map((f) => f.key)].includes(i.field)),
)

function kindChanged() {
  if (form.kind === 'service') data.protocol ||= 'tcp'
  issues.value = []
}

async function save() {
  busy.value = true
  issues.value = []
  error.value = ''
  const body = { ...form, name: form.name.trim(), data: clean(form.kind, data) }
  try {
    if (editing) await api('PUT', `/objects/${props.object.id}`, { ...body, version: props.object.version })
    else await api('POST', '/objects', body)
    await loadConfig()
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
  <dialog ref="dialog" class="section m-auto w-[38rem] max-w-full text-fg" aria-labelledby="object-title" @close="emit('close')">
    <h2 id="object-title" class="section-title">{{ editing ? t('Edit {name}', { name: object.name }) : t('New definition') }}</h2>
    <form class="grid grid-cols-[11rem_1fr] items-start gap-x-3 gap-y-2.5 p-4" novalidate @submit.prevent="save">
      <label for="f-name" class="lbl">{{ t('Name') }}</label>
      <div>
        <input id="f-name" v-model="form.name" class="field w-full" autofocus maxlength="100" :aria-invalid="!!issue('name')" />
        <p v-if="issue('name')" class="text-err">{{ issue('name') }}</p>
      </div>
      <label for="f-kind" class="lbl">{{ t('Type') }}</label>
      <select id="f-kind" v-model="form.kind" class="field" :disabled="editing" @change="kindChanged">
        <option v-for="k in choices" :key="k" :value="k">{{ t(kinds[k].label) }}</option>
      </select>
      <template v-for="f in fields" :key="form.kind + f.key">
        <label :for="'f-' + f.key" class="lbl">{{ t(f.label) }}</label>
        <div>
          <RefField
            v-if="f.type === 'ref' || f.type === 'refs'"
            v-model="data[f.key]"
            :field="f"
            :self="object.id"
            :input-id="'f-' + f.key"
            :invalid="!!issue(f.key)"
          />
          <select v-else-if="f.type === 'select'" :id="'f-' + f.key" v-model="data[f.key]" class="field w-full">
            <option v-for="[v, label] in f.options" :key="v" :value="v">{{ t(label) }}</option>
          </select>
          <input
            v-else
            :id="'f-' + f.key"
            v-model="data[f.key]"
            class="field w-full"
            :type="f.type"
            :placeholder="f.example"
            :aria-invalid="!!issue(f.key)"
          />
          <p v-if="issue(f.key)" class="text-err">{{ issue(f.key) }}</p>
          <p v-else-if="f.hint" class="text-fg-muted">{{ t(f.hint) }}</p>
        </div>
      </template>
      <label for="f-comment" class="lbl">{{ t('Comment') }}</label>
      <div>
        <input id="f-comment" v-model="form.comment" class="field w-full" :aria-invalid="!!issue('comment')" />
        <p v-if="issue('comment')" class="text-err">{{ issue('comment') }}</p>
      </div>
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
  </dialog>
</template>
