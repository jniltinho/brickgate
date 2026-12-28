<script setup>
// A picture for each kind of object, as UTM has: the list is read faster.
import { computed } from 'vue'
import { Boxes, EthernetPort, FolderTree, Globe, Monitor, Network, Plug, Rows3, User } from 'lucide-vue-next'
import { byId } from '../api'

const props = defineProps({ id: String })
const icons = {
  host: Monitor,
  network: Network,
  range: Rows3,
  dns_host: Globe,
  dns_group: Globe,
  network_group: FolderTree,
  service: Plug,
  service_group: Boxes,
  interface: EthernetPort,
}
const icon = computed(() => {
  const kind = byId(props.id)?.kind
  if (kind) return icons[kind]
  if (props.id.startsWith('account:')) return User
  return props.id.startsWith('net:') ? Globe : props.id.endsWith(':network') ? Network : EthernetPort
})
</script>

<template>
  <component :is="icon" class="size-4 flex-none text-link" aria-hidden="true" />
</template>
