<script setup>
// The form of a new rule, filled in from a flow. What has no definition yet has its own form before it; each one is
// saved only by its button, and leaving one leaves them all.
import { computed, ref } from 'vue'
import { t } from '../i18n'
import { ruleOf, stepsOf } from '../usage'
import ObjectDialog from '../dialogs/ObjectDialog.vue'

const props = defineProps({ flow: Object, make: Function }) // make: something else than a rule, from the flow and the definitions
const emit = defineEmits(['close'])
const steps = stepsOf(props.flow)
const at = ref(0)
const made = {}
let saved = false
const step = computed(() => steps[at.value])
const object = computed(() => step.value?.object || (props.make || ruleOf)(props.flow, made))
const note = computed(() =>
  step.value
    ? props.make
      ? t('An exception needs a definition for this. Step {n} of {total}: the exception comes after it.', {
          n: at.value + 1,
          total: steps.length + 1,
        })
      : t('A rule needs a definition for this. Step {n} of {total}: the rule comes after it.', { n: at.value + 1, total: steps.length + 1 })
    : props.make
      ? t('Connections opened from the source to this service of the destination are not inspected any more, in both directions.')
      : t('The rule is about the address, which many sites may share, and not about the application.'),
)
function done(id) {
  saved = true
  if (step.value) made[step.value.key] = id
}
function closed() {
  if (!saved || !step.value) return emit('close')
  saved = false
  at.value++
}
</script>

<template>
  <ObjectDialog :key="at" :object="object" :choices="[object.kind]" :note="note" @saved="done" @close="closed" />
</template>
