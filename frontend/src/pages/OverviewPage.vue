<script setup>
// How many definitions there are, by type; each line opens its list.
import { computed } from 'vue'
import { config } from '../api'
import { t } from '../i18n'
import { classes, kinds } from '../kinds'

const boxes = computed(() =>
  [
    ['Network definitions', 'network', '/definitions/networks', config.automatic, 'Automatic'],
    ['Service definitions', 'service', '/definitions/services', config.predefined, 'Predefined'],
    ['Time period definitions', 'time', '/definitions/time-periods'],
  ].map(([label, of, to, fixed, name]) => {
    const lines = classes[of].map((k) => ({ kind: k, label: kinds[k].label, n: config.objects.filter((o) => o.kind === k).length }))
    if (fixed) lines.push({ kind: 'fixed', label: name, n: fixed.length })
    return { label, to, lines, total: lines.reduce((sum, l) => sum + l.n, 0) }
  }),
)
</script>

<template>
  <div class="grid grid-cols-2 items-start gap-3">
    <section v-for="b in boxes" :key="b.to" class="section">
      <h2 class="section-title">{{ t(b.label) }}</h2>
      <table class="list">
        <thead>
          <tr>
            <th scope="row">{{ t('Total') }}</th>
            <th class="w-24 !text-right">{{ b.total }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="l in b.lines" :key="l.kind">
            <td>
              <RouterLink :to="{ path: b.to, query: { type: l.kind } }" class="linkbtn">{{ t(l.label) }}</RouterLink>
            </td>
            <td class="text-right">{{ l.n }}</td>
          </tr>
        </tbody>
      </table>
    </section>
  </div>
</template>
