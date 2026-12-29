<script setup>
// The uplinks in their order: a line for each family, with whether it is in use, its delay and its loss.
import { computed } from 'vue'
import { nameOf } from '../api'
import { t, when } from '../i18n'
import { number } from '../links'

const props = defineProps({ uplinks: Array, full: Boolean })
const reasons = { silent: 'No answer', cable: 'No cable', gateway: 'No gateway' }
const state = (f) =>
  f.works ? [t('Works'), 'text-ok'] : f.problem ? [t(reasons[f.problem]), 'text-err'] : [t('Answers again'), 'text-warn']
const rows = computed(() =>
  props.uplinks.flatMap((u, i) =>
    [
      ['IPv4', u.ipv4],
      ['IPv6', u.ipv6],
    ]
      .filter(([, f]) => f)
      .map(([family, f]) => {
        const heard = f.targets.filter((x) => x.answers)
        const best = heard.length ? heard.reduce((a, b) => (b.loss < a.loss ? b : a)) : null
        return { key: u.id + family, position: i + 1, u, family, f, best, loss: Math.min(...f.targets.map((x) => x.loss), 100) }
      }),
  ),
)
const ms = (n) => `${number(n)} ms`
</script>

<template>
  <table class="list">
    <thead>
      <tr>
        <th>{{ t('Uplink') }}</th>
        <th>{{ t('Family') }}</th>
        <th>{{ t('State') }}</th>
        <th v-if="full">{{ t('Since') }}</th>
        <th v-if="full">{{ t('Gateway') }}</th>
        <th v-if="full">{{ t('Asked') }}</th>
        <th class="!text-right">{{ t('Delay') }}</th>
        <th class="!text-right">{{ t('Loss') }}</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="r in rows" :key="r.key">
        <td class="font-semibold">{{ r.position }}. {{ nameOf(r.u.id) }}</td>
        <td>{{ r.family }}</td>
        <td class="whitespace-nowrap">
          <b :class="state(r.f)[1]">[{{ state(r.f)[0] }}]</b> <b v-if="r.f.used && r.f.gateway">{{ t('In use') }}</b>
        </td>
        <td v-if="full" class="whitespace-nowrap">{{ when(Date.parse(r.f.since)) }}</td>
        <td v-if="full">{{ r.f.gateway || '—' }}</td>
        <td v-if="full">
          <span v-for="x in r.f.targets" :key="x.address" class="mr-3 whitespace-nowrap" :class="{ 'text-err': !x.answers }">{{
            x.address
          }}</span>
        </td>
        <td class="!text-right tabular-nums">{{ r.best ? ms(r.best.delay) : '—' }}</td>
        <td class="!text-right tabular-nums">{{ r.f.targets.length ? `${r.loss}%` : '—' }}</td>
      </tr>
    </tbody>
  </table>
</template>
