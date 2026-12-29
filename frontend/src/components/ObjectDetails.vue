<script setup>
// Everything about an object, under its line: what it has, who uses it, what it uses, and who changed it last.
import { computed, ref, watch } from 'vue'
import { api, byId, config, nameOf } from '../api'
import { countryName } from '../countries'
import { t, weekday, when } from '../i18n'
import { kinds, labelOf, toForm } from '../kinds'
import { linkTo } from '../menu'
import ListState from './ListState.vue'
import ObjectIcon from './ObjectIcon.vue'

const props = defineProps({ object: Object })
const isRef = (f) => f.type === 'ref' || f.type === 'refs'
const fields = computed(() => {
  const k = kinds[props.object.kind]
  if (!k) return []
  const d = toForm(props.object.kind, props.object.data)
  return k.fields
    .filter((f) => !isRef(f) && (!f.when || f.when(d)) && d[f.key] != null && d[f.key] !== '' && d[f.key]?.length !== 0)
    .map((f) => [f, d[f.key]])
})
function show(f, v) {
  if (f.type === 'checkbox') return v ? t('On') : t('Off')
  if (f.type === 'select') return t(f.options.find(([id]) => id === v)?.[1] || String(v))
  if (f.type === 'addresses') return v.map((a) => `${a.address} (${a.name})`).join(', ')
  if (f.type === 'country') return countryName(v.toUpperCase())
  if (f.type === 'weekdays') return v.map((d) => weekday(d, 'long')).join(', ')
  if (f.type === 'datetime-local') return v.replace('T', ' ')
  return [v].flat().join(', ')
}
const needs = computed(() => {
  if (!kinds[props.object.kind]) return []
  const d = toForm(props.object.kind, props.object.data || {})
  const ids = (kinds[props.object.kind]?.fields || []).filter(isRef).flatMap((f) => [d[f.key] || []].flat())
  return [...new Set(ids)]
})
const uses = ref(null)
const error = ref('')
watch(
  () => [props.object.id, config.revision.number],
  async () => {
    try {
      uses.value = await api('GET', `/objects/${encodeURIComponent(props.object.id)}/uses`)
      error.value = ''
    } catch (e) {
      error.value = e.message
    }
  },
  { immediate: true },
)
const last = computed(() => config.changed?.[props.object.version])
</script>

<template>
  <div class="details">
    <section v-if="fields.length">
      <h3>{{ t('Content') }}</h3>
      <dl>
        <template v-for="[f, v] in fields" :key="f.key">
          <dt>{{ t(f.label) }}</dt>
          <dd>{{ show(f, v) }}</dd>
        </template>
      </dl>
    </section>
    <section v-if="object.kind === 'address_list' && !object.data.networks">
      <h3>{{ t('State') }}</h3>
      <ListState :id="object.id" full />
    </section>
    <section>
      <h3>{{ t('Used by') }}</h3>
      <p v-if="error" class="text-err" role="alert">{{ error }}</p>
      <ul v-else-if="uses?.length">
        <li v-for="u in uses" :key="u.object">
          <RouterLink :to="linkTo({ ...byId(u.object), id: u.object, kind: u.kind }).to" class="linkbtn">{{
            labelOf({ ...byId(u.object), id: u.object, kind: u.kind })
          }}</RouterLink>
          <span class="text-fg-muted">
            —
            {{
              linkTo({ id: u.object, kind: u.kind })
                .place.map((x) => t(x))
                .join(' → ')
            }}</span
          >
        </li>
      </ul>
      <p v-else-if="uses" class="text-fg-muted">{{ t('Nothing uses it.') }}</p>
    </section>
    <section v-if="needs.length">
      <h3>{{ t('It uses') }}</h3>
      <ul>
        <li v-for="id in needs" :key="id" class="flex items-center gap-1.5">
          <ObjectIcon :id="id" />
          <RouterLink :to="linkTo(byId(id) || { id }).to" class="linkbtn">{{ nameOf(id) }}</RouterLink>
        </li>
      </ul>
    </section>
    <section v-if="object.kind">
      <h3>{{ t('Last change') }}</h3>
      <p v-if="last">{{ t('{date}, by {author}, from {source}', { date: when(last.at), author: last.author, source: t(last.source) }) }}</p>
      <p v-else class="text-fg-muted">{{ t('It came with the system') }}</p>
    </section>
  </div>
</template>
