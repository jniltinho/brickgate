// What the SSH server of the machine does now, and the users that may use it.
import { reactive } from 'vue'
import { api } from './api'

export const shell = reactive({ known: false, installed: false, running: false, passwords: false, keys: false, root: '', users: [] })

export async function loadShell() {
  try {
    Object.assign(shell, await api('GET', '/shell'), { known: true })
  } catch {
    shell.known = false // the agent is not running, which the page says
  }
}
