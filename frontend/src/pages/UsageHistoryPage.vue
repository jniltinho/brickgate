<script setup>
// How much each host and application used, by hour or day. What is shown is in the address of the page.
import { useUsage } from '../usage'
import { t } from '../i18n'
import UsageHead from '../components/UsageHead.vue'
import UsageHistory from '../components/UsageHistory.vue'

const { chosen, set, route } = useUsage()
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-3">
    <section class="section"><UsageHead :chosen="chosen" @choose="set({ interface: $event })" /></section>
    <UsageHistory
      :inter="chosen"
      :period="route.query.period"
      :from="route.query.from"
      :to="route.query.to"
      :application="route.query.application"
      @choose="set"
    />
    <p class="text-fg-muted">
      {{ t('A line is an address, not a person: DHCP gives it to another machine, and IPv6 changes it.') }}
    </p>
  </div>
</template>
