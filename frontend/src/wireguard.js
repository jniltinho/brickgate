// WireGuard and its devices, asked while a page that shows them is open.
import { onMounted, onUnmounted, reactive } from 'vue'
import { api } from './api'

export const wireguard = reactive({ running: false, problem: '', devices: [], known: false, error: '' })

export async function loadWireGuard() {
  try {
    const st = await api('GET', '/wireguard', undefined, true)
    Object.assign(wireguard, { running: st.running, problem: st.problem || '', devices: st.devices, known: true, error: '' })
  } catch (e) {
    Object.assign(wireguard, { known: false, error: e.message })
  }
}

export function useWireGuard() {
  let timer
  onMounted(() => (loadWireGuard(), (timer = setInterval(loadWireGuard, 5000))))
  onUnmounted(() => clearInterval(timer))
}
