<script setup>
// The objects that refer to one, as the server knows them.
import { onMounted, ref } from 'vue'
import { api, byId } from '../api'
import { labelOf } from '../kinds'

const props = defineProps({ object: Object })
const emit = defineEmits(['loaded'])
const uses = ref(null)
const error = ref('')
onMounted(async () => {
  try {
    uses.value = await api('GET', `/objects/${encodeURIComponent(props.object.id)}/uses`)
    emit('loaded', uses.value)
  } catch (e) {
    error.value = e.message
  }
})
</script>

<template>
  <p v-if="error" class="text-err" role="alert">{{ error }}</p>
  <template v-if="uses?.length">
    <p><slot name="some" /></p>
    <ul class="max-h-80 list-disc overflow-auto pl-5">
      <li v-for="u in uses" :key="u.object">{{ labelOf({ ...byId(u.object), id: u.object, kind: u.kind }) }}</li>
    </ul>
  </template>
  <p v-else-if="uses"><slot name="none" /></p>
</template>
