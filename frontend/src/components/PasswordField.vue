<script setup>
// A password, with a strong one a click away: it is made here, shown, and copied to be handed over.
import { ref } from 'vue'
import { Copy, Eye, EyeOff, WandSparkles } from 'lucide-vue-next'
import { t } from '../i18n'
import { newPassword } from '../password'
import { toast, toastError } from '../toast'

defineProps({ inputId: String, invalid: Boolean })
const model = defineModel()
const seen = ref(false)
function generate() {
  model.value = newPassword()
  seen.value = true
}
async function copy() {
  try {
    await navigator.clipboard.writeText(model.value)
    toast(t('The password was copied'))
  } catch {
    toastError(new Error(t('The browser did not let it be copied: select it and copy it by hand')))
  }
}
</script>

<template>
  <div class="refbox flex items-center">
    <input
      :id="inputId"
      v-model="model"
      :type="seen ? 'text' : 'password'"
      class="h-7 min-w-0 flex-1 bg-transparent px-1.5"
      :class="{ 'font-mono': seen }"
      autocomplete="new-password"
      spellcheck="false"
      :aria-invalid="invalid"
    />
    <button type="button" class="refbtn" :title="t('Generate a password')" :aria-label="t('Generate a password')" @click="generate">
      <WandSparkles class="tone-add size-4" />
    </button>
    <button
      type="button"
      class="refbtn"
      :title="seen ? t('Hide') : t('Show')"
      :aria-label="seen ? t('Hide') : t('Show')"
      @click="seen = !seen"
    >
      <component :is="seen ? EyeOff : Eye" class="size-4" />
    </button>
    <button type="button" class="refbtn" :disabled="!model" :title="t('Copy')" :aria-label="t('Copy')" @click="copy">
      <Copy class="size-4" />
    </button>
  </div>
</template>
