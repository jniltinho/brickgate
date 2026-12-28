<script setup>
// A change that could have cut this browser off: it is undone unless someone who still gets here keeps it.
import { onUnmounted, ref } from 'vue'
import { TriangleAlert } from 'lucide-vue-next'
import { api, canChange, config, loadConfig } from '../api'
import { t } from '../i18n'
import { toast, toastError } from '../toast'

const { revision, author, remaining } = config.waiting
const end = performance.now() + remaining * 1000
const left = ref(Math.ceil(remaining))
const busy = ref(false)
const timer = setInterval(async () => {
  left.value = Math.max(0, Math.ceil((end - performance.now()) / 1000))
  if (left.value > 0 || busy.value || performance.now() < end + 1000) return
  clearInterval(timer)
  await finish('The change was undone')
}, 250)
onUnmounted(() => clearInterval(timer))

async function finish(message) {
  try {
    await loadConfig()
    toast(t(message))
  } catch (e) {
    toastError(e)
  }
}
async function answer(action, message) {
  busy.value = true
  try {
    for (let i = 0; ; i++) {
      try {
        await api('POST', `/revisions/${revision}/${action}`)
        break
      } catch (e) {
        // 421: this connection is older than the change, and the server closed it. The next one is new.
        if (e.status !== 421 || i === 5) throw e
        await new Promise((r) => setTimeout(r, 300))
      }
    }
    await finish(message)
  } catch (e) {
    if (e.status === 0) return location.reload() // a new certificate: only a page load lets the browser ask about it
    toastError(e)
    await loadConfig().catch(() => {})
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div
    class="mb-3 flex items-center gap-3 rounded-(--radius) border border-warn bg-warn-soft px-3 py-2 text-fg"
    role="alert"
    aria-live="off"
  >
    <TriangleAlert class="size-5 flex-none text-warn" aria-hidden="true" />
    <p class="flex-1">
      {{
        t('{author} changed who reaches this firewall, or how. Without a confirmation the change is undone in {n} seconds.', {
          author,
          n: left,
        })
      }}
    </p>
    <template v-if="canChange()">
      <button type="button" class="btn btn-main" :disabled="busy" @click="answer('confirm', 'The change is final')">
        {{ t('Keep the change') }}
      </button>
      <button type="button" class="btn" :disabled="busy" @click="answer('undo', 'The change was undone')">{{ t('Undo now') }}</button>
    </template>
  </div>
</template>
