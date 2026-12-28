<script setup>
import { t, weekday } from '../i18n'
import { weekdays } from '../periods'

defineProps({ inputId: String, invalid: Boolean })
const model = defineModel()
const change = (day, on) => (model.value = weekdays.filter((d) => (d === day ? on : model.value?.includes(d))))
</script>

<template>
  <div :id="inputId" class="flex flex-wrap gap-1" role="group" :aria-label="t('Days')">
    <label v-for="day in weekdays" :key="day" class="day" :class="{ invalid }" :title="weekday(day, 'long')">
      <input
        type="checkbox"
        class="sr-only"
        :checked="model?.includes(day)"
        :aria-label="weekday(day, 'long')"
        :aria-invalid="invalid"
        @change="change(day, $event.target.checked)"
      />{{ weekday(day) }}
    </label>
  </div>
</template>
