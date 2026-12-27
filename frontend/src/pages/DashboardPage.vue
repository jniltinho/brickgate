<script setup>
import { computed } from 'vue'
import { config, session } from '../api'
import { t, when } from '../i18n'
import { classes } from '../kinds'

const count = (kinds) => config.objects.filter((o) => kinds.includes(o.kind)).length
const facts = computed(() => [
  [t('Version'), session.account.version],
  [t('Host name'), config.objects.find((o) => o.kind === 'system')?.data.hostname],
  [t('Revision'), config.revision.number],
  [t('Last change'), config.revision.number ? `${when(config.revision.at)} — ${config.revision.author}` : '—'],
  [t('Network definitions'), count(classes.network)],
  [t('Service definitions'), count(classes.service)],
])
</script>

<template>
  <section class="section max-w-3xl">
    <h1 class="section-title">{{ t('Dashboard') }}</h1>
    <dl class="grid grid-cols-[14rem_1fr] gap-y-1.5 p-4">
      <template v-for="[label, value] in facts" :key="label">
        <dt class="text-fg-muted">{{ label }}</dt>
        <dd>{{ value }}</dd>
      </template>
    </dl>
  </section>
</template>
