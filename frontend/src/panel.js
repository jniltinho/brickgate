// The open form, and what asks before what was typed in it is lost.
import { reactive } from 'vue'

export const panel = reactive({ dirty: null, answer: null, asked: 0 }) // dirty tells whether an open form has changes

// dirty: of one form; without it, of all that are open
export function mayLeave(dirty = panel.dirty) {
  if (!dirty?.()) return true
  panel.asked++ // a dialog of its own: the last one may still be closing, and would answer this too
  return new Promise((answer) => (panel.answer = answer)).then((yes) => {
    if (yes) panel.dirty = null
    return yes
  })
}
globalThis.addEventListener?.('beforeunload', (e) => panel.dirty?.() && e.preventDefault())
