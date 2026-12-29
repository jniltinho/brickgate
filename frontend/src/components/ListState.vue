<script setup>
// What the firewall has of a published address list: in short for its line, or everything for its details.
import { computed } from 'vue'
import { serverText, t, when } from '../i18n'
import { fetching, listOf } from '../lists'
import { number } from '../links'
import BusyIcon from './BusyIcon.vue'

const props = defineProps({ id: String, full: Boolean })
const x = computed(() => listOf(props.id))
const fetched = computed(() => x.value && !x.value.at.startsWith('0001'))
</script>

<template>
  <dl v-if="full && x">
    <dt>{{ t('Networks') }}</dt>
    <dd>{{ number(x.count) }}</dd>
    <dt>{{ t('Fetched') }}</dt>
    <dd>
      {{ fetched ? when(Date.parse(x.at)) : t('Never') }}
      <span v-if="fetched" class="text-fg-muted">{{ t('{a} added, {r} removed', { a: number(x.added), r: number(x.removed) }) }}</span>
    </dd>
    <dt>{{ t('Next time') }}</dt>
    <dd>{{ when(Math.max(Date.parse(x.next), Date.now())) }}</dd>
    <template v-if="x.problem">
      <dt>{{ t('Problem') }}</dt>
      <dd class="text-err">{{ serverText(x.problem) }}</dd>
    </template>
    <template v-if="x.refused">
      <dt>{{ t('Left out') }}</dt>
      <dd>
        {{ number(x.refused) }}
        <span class="text-fg-muted">{{ t('they would hit the firewall, a private network or who reaches the console') }}</span>
        <div>{{ x.some.join(', ') }}<template v-if="x.refused > x.some.length">…</template></div>
      </dd>
    </template>
  </dl>
  <span v-else-if="!full && fetching(id)" class="text-fg-muted"><BusyIcon busy /></span>
  <span
    v-else-if="!full && x"
    class="font-semibold whitespace-nowrap"
    :class="x.problem ? 'text-err' : fetched ? 'text-ok' : 'text-fg-muted'"
  >
    [{{ x.problem ? t('Not fetched') : fetched ? t('{n} networks', { n: number(x.count) }) : t('Waiting') }}]
  </span>
</template>
