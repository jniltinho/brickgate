<script setup>
// A list of short texts, one in each line, typed or from a file; what follows # or ; is a comment.
import { ref } from 'vue'
import { t } from '../i18n'

defineProps({ inputId: String, invalid: Boolean, example: String })
const model = defineModel()
const text = ref((model.value || []).join('\n'))
function read() {
  const lines = text.value.split('\n').map((x) => x.replace(/[#;].*/, '').trim())
  model.value = lines.filter(Boolean)
}
async function pick(e) {
  const file = e.target.files[0]
  if (!file) return
  text.value = await file.text()
  read()
}
</script>

<template>
  <textarea
    :id="inputId"
    v-model="text"
    class="field h-32 w-full font-mono"
    spellcheck="false"
    :placeholder="example"
    :aria-invalid="invalid"
    @input="read"
  />
  <input
    type="file"
    accept=".txt,.list,.netset,text/plain"
    class="field mt-1 w-full"
    :aria-label="t('Take them from a file')"
    @change="pick"
  />
</template>
