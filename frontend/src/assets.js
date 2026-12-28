// The objects a field may refer to, and the one that is being dragged from the list, or from another field.
import { ref } from 'vue'
import { config } from './api'
import { classes } from './kinds'

export const dragged = ref(null)

export const candidates = (field, self, form) =>
  [
    ...config.objects.filter((o) => classes[field.of].includes(o.kind)),
    ...(field.of === 'network' ? config.automatic : []),
    ...(field.of === 'account' ? config.automatic.filter((o) => o.id.startsWith('account:')) : []),
    ...(field.of === 'service' ? config.predefined : []),
  ].filter((o) => o.id !== self && (!field.only || field.only(o, form)))

// put gives the new value of a field that receives an object: a list grows, a single reference is replaced.
export const put = (field, value, id) => (field.type === 'refs' ? [...new Set([...(value || []), id])] : id)
