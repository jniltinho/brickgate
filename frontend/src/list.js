// The state of a list: what is searched, its order, its page and the chosen lines. Search, type, order and page are in
// the address, so that Back and a copied address bring the same list; the lines per page belong to the browser.
import { computed, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

const KEY = 'brickgate.lines'
export const sizes = [10, 25, 50, 100, 250]
const stored = Number(globalThis.localStorage?.getItem(KEY))
const size = ref(sizes.includes(stored) ? stored : 50)

const natural = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })
export const compare = (a, b) => (typeof a === 'number' && typeof b === 'number' ? a - b : natural.compare(a ?? '', b ?? ''))

// arrange gives the lines that have every word, and are of the type, in the order asked for ("-name" goes down)
export function arrange(rows, { find, type, sort }) {
  const words = find.toLowerCase().split(/\s+/).filter(Boolean)
  const out = rows.filter((r) => (!type || r.types.includes(type)) && words.every((w) => r.text.includes(w)))
  if (!sort) return out
  const [by, sign] = sort[0] === '-' ? [sort.slice(1), -1] : [sort, 1]
  return out.sort((a, b) => sign * compare(a.sort[by], b.sort[by]))
}

// rows is a computed list of { id, text, types, sort: { column: value } }. A list with positions is only in their order.
export function useList(rows, { ordered } = {}) {
  const route = useRoute()
  const router = useRouter()
  const read = (q) => ({
    find: q.find || '',
    type: q.type || '',
    sort: (!ordered && q.sort) || '',
    page: Math.max(1, Math.trunc(q.page) || 1),
  })
  const state = reactive(read(route.query))
  const path = route.path
  watch(
    () => route.query,
    (q) => route.path === path && Object.assign(state, read(q)),
  )
  watch(
    () => [state.find, state.type, state.sort],
    () => {
      const q = read(route.query)
      if (q.find !== state.find || q.type !== state.type || q.sort !== state.sort) state.page = 1 // not by Back, which has its page
    },
  )
  watch(size, () => (state.page = 1))
  watch(state, () => {
    const others = Object.fromEntries(Object.entries(route.query).filter(([k]) => !(k in state))) // of the page
    const query = { ...others, ...Object.fromEntries(Object.entries(state).filter(([k, v]) => v && !(k === 'page' && v === 1))) }
    if (route.path !== path) return // the page is fading away
    if (JSON.stringify(read(route.query)) !== JSON.stringify({ ...state })) router.replace({ query })
  })
  watch(size, (n) => localStorage.setItem(KEY, n))

  const found = computed(() => arrange(rows.value, state))
  const pages = computed(() => Math.max(1, Math.ceil(found.value.length / size.value)))
  const page = computed(() => Math.min(state.page, pages.value)) // fewer than there were
  const shown = computed(() => found.value.slice((page.value - 1) * size.value, page.value * size.value))

  const chosen = reactive(new Set())
  watch(rows, (all) => chosen.forEach((id) => all.some((r) => r.id === id) || chosen.delete(id)))
  return { state, size, found, pages, page, shown, chosen, total: computed(() => rows.value.length) }
}
