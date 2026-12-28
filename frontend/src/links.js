// The network devices of the firewall as they are now, asked while a page that shows them is open.
import { onMounted, onUnmounted, reactive } from 'vue'
import { api } from './api'
import { locale } from './i18n'

export const links = reactive({ list: [], known: false })

// linkOf finds the device of an interface; undefined when the machine does not have it.
export const linkOf = (d) => links.list.find((l) => (d.vlan ? l.card === d.device && l.tag === d.vlan : l.name === d.device))
export const cards = () => links.list.filter((l) => l.mac && !l.card)

async function load() {
  try {
    links.list = (await api('GET', '/links', undefined, true)) || []
    links.known = links.list.length > 0
  } catch {
    links.known = false // without an answer nothing is said about the devices
  }
}

export function useLinks() {
  let timer
  onMounted(() => (load(), (timer = setInterval(load, 5000))))
  onUnmounted(() => clearInterval(timer))
}

export const number = (n) => new Intl.NumberFormat(locale(), { maximumFractionDigits: n < 10 ? 1 : 0 }).format(n)
export function bits(n) {
  const i = n < 1000 ? 0 : Math.min(Math.floor(Math.log10(n) / 3), 3)
  return `${number(n / 1000 ** i)} ${['bit/s', 'kbit/s', 'Mbit/s', 'Gbit/s'][i]}`
}
export function bytes(n) {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  const i = n < 1 ? 0 : Math.min(Math.floor(Math.log2(n) / 10), units.length - 1)
  return `${(n / 1024 ** i).toFixed(i ? 1 : 0)} ${units[i]}`
}
