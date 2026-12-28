<script setup>
// One of a few answers, each with a line that says what it does.
defineProps({ name: String, legend: String, options: Array, disabled: Boolean })
const model = defineModel()
</script>

<template>
  <fieldset class="grid gap-2" :disabled="disabled">
    <legend class="mb-1.5 font-semibold">{{ legend }}</legend>
    <label v-for="o in options" :key="o.value" class="choice">
      <input
        v-model="model"
        type="radio"
        :name="name"
        :value="o.value"
        class="mt-0.5 size-4 flex-none"
        :aria-labelledby="`${name}-${o.value}`"
        :aria-describedby="`${name}-${o.value}-about`"
      />
      <span
        ><b :id="`${name}-${o.value}`" class="block font-semibold">{{ o.title }}</b
        ><span :id="`${name}-${o.value}-about`" class="text-fg-muted">{{ o.about }}</span></span
      >
    </label>
  </fieldset>
</template>

<style scoped>
.choice {
  display: flex;
  gap: 0.7rem;
  padding: 0.55rem 0.8rem;
  background: var(--color-field);
  border: 1px solid var(--color-line);
  border-radius: var(--radius);
  cursor: pointer;
}
.choice:hover {
  background: var(--color-row-hover);
}
.choice:has(:checked) {
  border-color: var(--color-action);
  box-shadow: inset 3px 0 var(--color-action);
}
.choice:has(:focus-visible) {
  outline: 2px solid var(--color-focus);
  outline-offset: 2px;
}
.choice input:focus-visible {
  outline: none;
}
fieldset:disabled .choice {
  opacity: 0.6;
  cursor: default;
}
</style>
