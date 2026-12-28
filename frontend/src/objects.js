// What the lists of objects share: the form beside them, the details in place, and the actions on the chosen lines.
import { computed, nextTick, ref } from 'vue'
import { Power, PowerOff, Trash2 } from 'lucide-vue-next'
import { api, byId, canChange, loadConfig } from './api'
import { t } from './i18n'
import { mayLeave } from './panel'
import { toast, toastError } from './toast'

export function useObjects(list, { switches } = {}) {
  const editing = ref(null)
  async function edit(o) {
    if (!(await mayLeave())) return
    editing.value = null // the form of another object is another form
    await nextTick()
    editing.value = o
  }

  const detailed = ref('')
  const details = (id) => (detailed.value = detailed.value === id ? '' : id)

  const erasing = ref(null)
  const picked = () => [...list.chosen].map(byId).filter(Boolean)
  async function batch(action, done) {
    const objects = picked().map(({ id, version }) => ({ id, version }))
    await api('POST', '/objects/batch', { action, objects })
    list.chosen.clear()
    await loadConfig()
    toast(done(objects.length))
  }
  const turn = (action, done) => () => batch(action, done).catch(toastError)
  const many = computed(() =>
    canChange()
      ? [
          ...(switches
            ? [
                { label: t('Turn on'), icon: Power, run: turn('enable', (n) => t('{n} objects were turned on', { n })) },
                { label: t('Turn off'), icon: PowerOff, run: turn('disable', (n) => t('{n} objects were turned off', { n })) },
              ]
            : []),
          { label: t('Delete'), icon: Trash2, danger: true, run: () => (erasing.value = picked()) },
        ]
      : null,
  )
  const erase = () => batch('delete', (n) => t('{n} objects were deleted', { n }))
  return { editing, edit, detailed, details, many, erasing, erase }
}
