// The form beside the page, and what asks before what was typed in it is lost.
import { reactive } from 'vue'

export const panel = reactive({ dirty: null, answer: null, asked: 0 }) // dirty tells whether the open form has changes

export function mayLeave() {
  if (!panel.dirty?.()) return true
  panel.asked++ // a dialog of its own: the last one may still be closing, and would answer this too
  return new Promise((answer) => (panel.answer = answer)).then((yes) => {
    if (yes) panel.dirty = null
    return yes
  })
}
globalThis.addEventListener?.('beforeunload', (e) => panel.dirty?.() && e.preventDefault())
