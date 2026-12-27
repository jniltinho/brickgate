<script setup>
// The additional addresses of an interface. Each keeps its identifier, which other objects refer to.
import { Plus, X } from 'lucide-vue-next'
import { t } from '../i18n'

defineProps({ inputId: String, invalid: Boolean })
const model = defineModel()
const newId = () => Array.from(crypto.getRandomValues(new Uint8Array(8)), (b) => b.toString(16).padStart(2, '0')).join('')
const add = () => (model.value = [...(model.value || []), { id: newId(), name: '', address: '' }])
</script>

<template>
  <div class="space-y-1">
    <div v-for="(a, i) in model" :key="a.id" class="flex gap-1">
      <input v-model.trim="a.name" class="field w-2/5" :placeholder="t('Name')" :aria-label="t('Name')" :aria-invalid="invalid" />
      <input v-model.trim="a.address" class="field w-3/5" placeholder="192.0.2.2/24" :aria-label="t('Address')" :aria-invalid="invalid" />
      <button
        type="button"
        class="btn px-2"
        :title="t('Remove {name}', { name: a.name })"
        :aria-label="t('Remove {name}', { name: a.name })"
        @click="model = model.toSpliced(i, 1)"
      >
        <X class="size-4" />
      </button>
    </div>
    <button :id="inputId" type="button" class="btn flex items-center gap-1" @click="add"><Plus class="size-4" />{{ t('Add') }}</button>
  </div>
</template>
