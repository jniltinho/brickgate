<script setup>
// The input of one field of a kind, by its type; the message of the server or the hint goes under it.
import { config } from '../api'
import { t } from '../i18n'
import AddressesField from './AddressesField.vue'
import KeysField from './KeysField.vue'
import LinesField from './LinesField.vue'
import PasswordField from './PasswordField.vue'
import CountryField from './CountryField.vue'
import RefField from './RefField.vue'
import ThemesField from './ThemesField.vue'
import ToggleSwitch from './ToggleSwitch.vue'
import WeekdaysField from './WeekdaysField.vue'

defineProps({ field: Object, form: Object, self: String, inputId: String, issue: String, current: Boolean })
defineEmits(['browse', 'current'])
const model = defineModel()
</script>

<template>
  <div>
    <RefField
      v-if="field.type === 'ref' || field.type === 'refs'"
      v-model="model"
      :field="field"
      :self="self"
      :form="form"
      :current="current"
      :input-id="inputId"
      :invalid="!!issue"
      @browse="$emit('browse')"
      @current="$emit('current')"
    />
    <PasswordField v-else-if="field.generate" v-model="model" :input-id="inputId" :invalid="!!issue" />
    <select v-else-if="field.type === 'select'" :id="inputId" v-model="model" class="field w-full">
      <option v-for="[v, label] in field.options" :key="v" :value="v">{{ t(label) }}</option>
    </select>
    <AddressesField v-else-if="field.type === 'addresses'" v-model="model" :input-id="inputId" :invalid="!!issue" />
    <CountryField v-else-if="field.type === 'country'" v-model="model" :input-id="inputId" :invalid="!!issue" />
    <LinesField v-else-if="field.type === 'lines'" v-model="model" :input-id="inputId" :invalid="!!issue" :example="field.example" />
    <ThemesField v-else-if="field.type === 'themes'" v-model="model" />
    <WeekdaysField v-else-if="field.type === 'weekdays'" v-model="model" :input-id="inputId" :invalid="!!issue" />
    <KeysField v-else-if="field.type === 'keys'" v-model="model" :input-id="inputId" :invalid="!!issue" />
    <textarea
      v-else-if="field.type === 'pem'"
      :id="inputId"
      v-model="model"
      class="field h-32 w-full font-mono"
      spellcheck="false"
      placeholder="-----BEGIN CERTIFICATE-----"
      :aria-invalid="!!issue"
    />
    <label v-else-if="field.type === 'checkbox'" class="flex min-h-(--control) items-center gap-2">
      <ToggleSwitch v-if="field.key === 'enabled'" :id="inputId" :on="!!model" @click="model = !model" />
      <input v-else :id="inputId" v-model="model" type="checkbox" class="size-4" />
      <span v-if="field.hint" class="text-fg-muted">{{ t(field.hint) }}</span>
    </label>
    <input
      v-else-if="field.type === 'list'"
      :id="inputId"
      :value="(model || []).join(', ')"
      class="field w-full"
      :placeholder="field.example"
      :aria-invalid="!!issue"
      @change="
        model = $event.target.value
          .split(/[\s,]+/)
          .filter(Boolean)
          .map(field.fix || String)
      "
    />
    <input
      v-else
      :id="inputId"
      v-model="model"
      class="field w-full"
      :class="{ 'font-mono': field.mono }"
      :type="field.type"
      :max="field.type === 'datetime-local' ? '2199-12-31T23:59' : undefined"
      :list="field.suggest && inputId + 'list'"
      :placeholder="field.example"
      :autocomplete="field.type === 'password' ? 'new-password' : undefined"
      :aria-invalid="!!issue"
    />
    <datalist v-if="field.suggest" :id="inputId + 'list'"><option v-for="x in field.suggest()" :key="x" :value="x" /></datalist>
    <p v-if="issue" class="mt-1 text-err">{{ issue }}</p>
    <p v-else-if="field.hint && field.type !== 'checkbox'" class="mt-1 text-fg-muted">
      {{ t(field.hint, { zone: config.time_zone || 'UTC' }) }}
    </p>
  </div>
</template>
