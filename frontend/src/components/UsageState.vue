<script setup>
// One line about the measuring of the network: off, running, or why it does not run. guide: also how to install it.
import { canChange } from '../api'
import { serverText, t } from '../i18n'
import { usage } from '../usage'

defineProps({ guide: Boolean })
const states = {
  off: ['bg-fg-muted', 'Network usage is not measured'],
  missing: ['bg-err', 'ntopng is not installed'],
  starting: ['bg-warn', 'ntopng is starting'],
  active: ['bg-ok', 'The network usage is measured'],
  failed: ['bg-err', 'Network usage does not run'],
}
const state = () => states[usage.state] || states.failed
</script>

<template>
  <div v-if="usage.known" class="border-b border-line bg-surface-2 px-3 py-2">
    <p class="flex flex-wrap items-center gap-2">
      <span class="size-2.5 flex-none rounded-full" :class="state()[0]" aria-hidden="true" />
      <b>{{ t(state()[1]) }}</b>
      <span v-if="usage.problem" class="text-err">{{ serverText(usage.problem) }}</span>
      <span v-if="usage.version && guide" class="text-fg-muted">ntopng {{ usage.version }}</span>
      <span v-if="usage.disk_full" class="text-warn">{{ t('The disk is nearly full: no history is written.') }}</span>
      <RouterLink v-if="!guide && canChange() && usage.state !== 'active'" to="/reporting/usage-settings" class="linkbtn">{{
        t('Settings')
      }}</RouterLink>
      <span class="ml-auto"><slot /></span>
    </p>
    <template v-if="guide && usage.state === 'missing'">
      <p class="mt-1">
        {{
          t(
            'The measuring is done by ntopng, a program of ntop.org that is not part of Debian nor of this firewall. An administrator installs it on the machine, and it starts by itself after that:',
          )
        }}
      </p>
      <pre class="mt-1 rounded-(--radius) border border-line bg-field px-2 py-1.5 wrap-anywhere whitespace-pre-wrap select-all">
wget -O /etc/apt/keyrings/ntop.asc https://packages.ntop.org/apt-stable/ntop.key
echo 'deb [signed-by=/etc/apt/keyrings/ntop.asc] https://packages.ntop.org/apt-stable/trixie x64/' > /etc/apt/sources.list.d/ntop.list
echo 'deb [signed-by=/etc/apt/keyrings/ntop.asc] https://packages.ntop.org/apt-stable/trixie all/' >> /etc/apt/sources.list.d/ntop.list
apt update && apt install --no-install-recommends ntopng</pre>
      <p class="mt-1 text-fg-muted">{{ t('Read docs/network-usage.md before: it says how to check the key and what else to set.') }}</p>
    </template>
  </div>
</template>
