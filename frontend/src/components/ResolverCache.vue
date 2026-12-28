<script setup>
// Empties the cache of the resolver.
import { ref } from 'vue'
import { api, byId } from '../api'
import { t } from '../i18n'
import { toast, toastError } from '../toast'
import BusyIcon from './BusyIcon.vue'

const busy = ref(false)
async function empty() {
  busy.value = true
  try {
    await api('DELETE', '/dns/cache')
    toast(t('The cache of the resolver was emptied'))
  } catch (e) {
    toastError(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section v-if="byId('dns').data.networks?.length" class="section" :aria-label="t('Resolver cache')">
    <h2 class="section-title">{{ t('Resolver cache') }}</h2>
    <div class="setbox">
      <div class="setform">
        <button type="button" class="btn btn-icon col-span-2 justify-self-start" :disabled="busy" @click="empty">
          <BusyIcon :busy="busy" />{{ t('Empty the cache') }}
        </button>
      </div>
      <p class="setabout">
        {{
          t(
            'What the resolver already knows is forgotten, and asked again. Use it when a name changed outside and the old address is still given.',
          )
        }}
      </p>
    </div>
  </section>
</template>
