// The VPN server and who is connected, asked while a page that shows them is open.
import { onMounted, onUnmounted, reactive } from 'vue'
import { api } from './api'

export const vpn = reactive({ running: false, problem: '', connections: [], known: false, error: '' })

export async function loadVPN() {
  try {
    const st = await api('GET', '/vpn', undefined, true)
    Object.assign(vpn, { running: st.running, problem: st.problem || '', connections: st.connections || [], known: true, error: '' })
  } catch (e) {
    Object.assign(vpn, { known: false, connections: [], error: e.message })
  }
}

export function useVPN() {
  let timer
  onMounted(() => (loadVPN(), (timer = setInterval(loadVPN, 5000))))
  onUnmounted(() => clearInterval(timer))
}
