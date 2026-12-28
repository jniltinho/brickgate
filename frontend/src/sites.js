// The state of the tunnels to other firewalls, asked while a page that shows them is open.
import { onMounted, onUnmounted, reactive } from 'vue'
import { api } from './api'

export const sites = reactive({ list: [], known: false })

export async function loadSites() {
  try {
    Object.assign(sites, { list: await api('GET', '/sites', undefined, true), known: true })
  } catch {
    sites.known = false
  }
}
export const siteOf = (id) => sites.list.find((s) => s.id === id)

export function useSites() {
  let timer
  onMounted(() => (loadSites(), (timer = setInterval(loadSites, 5000))))
  onUnmounted(() => clearInterval(timer))
}
