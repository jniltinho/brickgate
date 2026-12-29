<script setup>
// A box of references to other objects. They are dragged from the list that the folder opens, found by typing, or
// created on the spot with the plus.
import { computed, ref, useId } from 'vue'
import { ArrowUp, FolderOpen, Plus, Trash2 } from 'lucide-vue-next'
import { canChange, nameOf } from '../api'
import { candidates, dragged, put } from '../assets'
import { t } from '../i18n'
import { classes } from '../kinds'
import ObjectDialog from '../dialogs/ObjectDialog.vue'
import ObjectIcon from './ObjectIcon.vue'

const props = defineProps({ field: Object, self: String, form: Object, inputId: String, invalid: Boolean, current: Boolean })
const emit = defineEmits(['browse', 'current'])
const model = defineModel()
const many = computed(() => props.field.type === 'refs')
const chosen = computed(() => (many.value ? model.value || [] : model.value ? [model.value] : []))
const options = computed(() => candidates(props.field, props.self, props.form).filter((o) => !chosen.value.includes(o.id)))
const text = ref('')
const unknown = ref(false)
const list = useId()

function add(final) {
  const wanted = text.value.trim().toLowerCase()
  const o = wanted && options.value.find((x) => x.name.toLowerCase() === wanted)
  unknown.value = final && !!wanted && !o
  if (o) take(o.id)
}
function take(id) {
  model.value = put(props.field, model.value, id)
  text.value = ''
  unknown.value = false
}
function remove(id) {
  model.value = many.value ? chosen.value.filter((x) => x !== id) : ''
}

const up = (i) => (model.value = chosen.value.with(i, chosen.value[i - 1]).with(i - 1, chosen.value[i]))

// only a field that can hold the dragged object lights up and takes it
const fits = computed(() => !!dragged.value && options.value.some((o) => o.id === dragged.value))
const over = ref(false)
function drop() {
  if (fits.value) take(dragged.value)
  over.value = false
}

const creating = ref(null) // starts with the name that was typed and not found
const create = () => (creating.value = { kind: classes[props.field.of][0], name: text.value.trim() })
</script>

<template>
  <div>
    <div
      class="refbox"
      :class="{ fits, over: over && fits, current }"
      @focusin="emit('current')"
      @dragover="fits && ($event.preventDefault(), (over = true))"
      @dragleave="over = false"
      @drop.prevent="drop"
    >
      <ul v-if="chosen.length" class="p-1">
        <li v-for="(id, i) in chosen" :key="id" class="picked">
          <span v-if="field.ordered" class="w-4 text-right tabular-nums text-fg-muted">{{ i + 1 }}</span>
          <ObjectIcon :id="id" /><span class="min-w-0 flex-1 truncate" :title="nameOf(id)">{{ nameOf(id) }}</span>
          <button
            v-if="field.ordered && i"
            type="button"
            :title="t('Move up')"
            :aria-label="t('Move {name} up', { name: nameOf(id) })"
            @click="up(i)"
          >
            <ArrowUp class="tone-edit size-3.5" />
          </button>
          <button type="button" :aria-label="t('Remove {name}', { name: nameOf(id) })" @click="remove(id)">
            <Trash2 class="tone-delete size-3.5" />
          </button>
        </li>
      </ul>
      <div class="flex items-center border-t border-line first:border-t-0">
        <input
          :id="inputId"
          v-model="text"
          class="min-w-0 flex-1 bg-transparent px-2"
          :list="list"
          :placeholder="fits ? t('Drop here') : t('Search by name')"
          :aria-invalid="invalid || unknown"
          @input="add(false)"
          @change="add(true)"
          @keydown.enter.prevent="add(true)"
        />
        <button type="button" class="refbtn" :title="t('Show the objects')" :aria-label="t('Show the objects')" @click="emit('browse')">
          <FolderOpen class="tone-edit size-4" />
        </button>
        <button
          v-if="canChange() && !field.only && classes[field.of].length"
          type="button"
          class="refbtn"
          :title="t('Create')"
          :aria-label="t('Create')"
          @click="create"
        >
          <Plus class="tone-add size-4" />
        </button>
      </div>
    </div>
    <datalist :id="list"><option v-for="o in options" :key="o.id" :value="o.name" /></datalist>
    <p v-if="unknown" class="text-err">{{ t('There is no object with this name') }}</p>
    <!-- outside of the form, whose submit would otherwise answer to the one of this dialog -->
    <Teleport to="body">
      <ObjectDialog v-if="creating" :object="creating" :choices="classes[field.of]" @saved="take" @close="creating = null" />
    </Teleport>
  </div>
</template>
