// The published address lists as the firewall has them, asked while the definitions are open.
import { computed, reactive } from 'vue'
import { api, config } from './api'
import { t } from './i18n'
import { number } from './links'
import { toast, toastError } from './toast'
import { every } from './usage'

const state = reactive({ byId: {}, busy: {} })
export const listOf = (id) => state.byId[id]
export const fetching = (id) => !!state.busy[id]
const published = computed(() => config.objects.some((o) => o.kind === 'address_list' && !o.data.networks))
const keep = (all) => (state.byId = Object.fromEntries(all.map((x) => [x.id, x])))

export function useLists() {
  every(3000, async () => {
    if (!published.value) return
    try {
      keep(await api('GET', '/lists', undefined, true))
    } catch {
      // the next one tells
    }
  })
}

export async function fetchNow(o) {
  state.busy[o.id] = true
  try {
    keep(await api('POST', `/lists/${o.id}/fetch`))
    toast(t('{name}: {n} networks', { name: o.name, n: number(state.byId[o.id].count) }))
  } catch (e) {
    toastError(e)
  } finally {
    delete state.busy[o.id]
  }
}
