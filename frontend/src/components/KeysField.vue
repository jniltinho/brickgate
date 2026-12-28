<script setup>
// Public keys and the user of the machine that each one signs in as.
import { Plus, X } from 'lucide-vue-next'
import { t } from '../i18n'
import { shell } from '../shell'

defineProps({ inputId: String, invalid: Boolean })
const model = defineModel()
const add = () =>
  (model.value = [...(model.value || []), { user: shell.users.find((u) => u.name !== 'root')?.name || 'loginuser', key: '' }])
</script>

<template>
  <div class="space-y-1">
    <div v-for="(k, i) in model" :key="i" class="flex gap-1">
      <input v-model.trim="k.user" class="field w-32" :list="inputId + 'users'" :aria-label="t('User')" :aria-invalid="invalid" />
      <input
        v-model.trim="k.key"
        class="field min-w-0 flex-1 font-mono"
        placeholder="ssh-ed25519 AAAA…"
        spellcheck="false"
        :aria-label="t('Public key')"
        :aria-invalid="invalid"
      />
      <button
        type="button"
        class="btn px-2"
        :title="t('Remove the key of {name}', { name: k.user })"
        :aria-label="t('Remove the key of {name}', { name: k.user })"
        @click="model = model.toSpliced(i, 1)"
      >
        <X class="size-4" />
      </button>
    </div>
    <datalist :id="inputId + 'users'"><option v-for="u in shell.users" :key="u.name" :value="u.name" /></datalist>
    <button :id="inputId" type="button" class="btn flex items-center gap-1" :aria-label="t('Add a key')" @click="add">
      <Plus class="size-4" />{{ t('Add a key') }}
    </button>
  </div>
</template>
