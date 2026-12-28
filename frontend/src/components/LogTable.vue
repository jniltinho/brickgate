<script setup>
// Entries of the firewall log. The rule is shown by its name of now, and leads to it.
import { ScanSearch } from 'lucide-vue-next'
import { canChange } from '../api'
import { t, when } from '../i18n'
import { captureOf, place, ruleName } from '../log'

defineProps({ entries: Array })
const actions = { allow: ['Allow', 'text-ok'], drop: ['Drop', 'text-err'], reject: ['Reject', 'text-err'], nat: ['NAT', 'text-info'] }
const end = (address, port) => (port ? (address.includes(':') ? `[${address}]:${port}` : `${address}:${port}`) : address)
</script>

<template>
  <table class="list">
    <thead>
      <tr>
        <th>{{ t('Date') }}</th>
        <th>{{ t('Action') }}</th>
        <th>{{ t('Rule') }}</th>
        <th>{{ t('Interfaces') }}</th>
        <th>{{ t('Protocol') }}</th>
        <th>{{ t('Source') }}</th>
        <th>{{ t('Destination') }}</th>
        <th class="!text-right">{{ t('Bytes') }}</th>
        <th v-if="canChange()" class="w-8"></th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="e in entries" :key="e.key">
        <td class="whitespace-nowrap tabular-nums">{{ when(e.at) }}</td>
        <td v-if="e.suppressed" colspan="8" class="text-warn">
          {{ t('{n} more packets were not written: the log was over its rate', { n: e.suppressed }) }}
        </td>
        <template v-else>
          <td class="font-semibold" :class="actions[e.action]?.[1]">{{ t(actions[e.action]?.[0] || e.action || '') }}</td>
          <td>
            <RouterLink v-if="place(e.rule)" :to="place(e.rule)" class="linkbtn">{{ ruleName(e.rule) }}</RouterLink>
            <template v-else>{{ ruleName(e.rule) }}</template>
          </td>
          <td>{{ [e.in, e.out].filter(Boolean).join(' → ') }}</td>
          <td>{{ e.protocol }}</td>
          <td class="tabular-nums">{{ end(e.source || '', e.source_port) }}</td>
          <td class="tabular-nums">{{ end(e.target || '', e.target_port) }}</td>
          <td class="!text-right tabular-nums">{{ e.length }}</td>
          <td v-if="canChange()">
            <RouterLink
              :to="captureOf(e)"
              class="linkbtn"
              :aria-label="t('Capture packets like this one')"
              :title="t('Capture packets like this one')"
              ><ScanSearch class="size-4"
            /></RouterLink>
          </td>
        </template>
      </tr>
    </tbody>
  </table>
</template>
