// spinner is true while busy() is, and for at least ms after it turned true: an icon still visibly turns when the
// server answers at once.
import { ref, watch } from 'vue'

export function spinner(busy, ms = 600) {
  const on = ref(false)
  let since = 0
  let timer = 0
  watch(
    busy,
    (now) => {
      clearTimeout(timer)
      if (now) {
        on.value = true
        since = Date.now()
      } else timer = setTimeout(() => (on.value = false), Math.max(0, ms - (Date.now() - since)))
    },
    { flush: 'sync' },
  )
  return on
}
