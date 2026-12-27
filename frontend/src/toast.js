// Short messages in the corner: what was done goes away by itself, a problem waits to be closed.
import { reactive } from 'vue'

export const toasts = reactive([])
let last = 0

export const dismiss = (id) => {
  const i = toasts.findIndex((x) => x.id === id)
  if (i >= 0) toasts.splice(i, 1)
}

export function toast(text, kind = 'ok') {
  const id = ++last
  toasts.push({ id, text, kind })
  if (toasts.length > 4) toasts.shift()
  if (kind === 'ok') setTimeout(dismiss, 4000, id)
}

export const toastError = (e) => toast(e.issues?.length ? e.issues.map((i) => i.message).join('; ') : e.message, 'err')
