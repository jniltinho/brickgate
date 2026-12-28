<script setup>
// Only in development (vp dev, at /components): every piece of the console in every state, to be seen in all themes.
import { ref } from 'vue'
import { Pencil, Plus, Trash2 } from 'lucide-vue-next'
import { config, session } from '../api'
import { useList } from '../list'
import { menu } from '../menu'
import { setTheme, theme, themes } from '../themes'
import ActionsMenu from '../components/ActionsMenu.vue'
import FlowCell from '../components/FlowCell.vue'
import FormField from '../components/FormField.vue'
import LoadingState from '../components/LoadingState.vue'
import ListTools from '../components/ListTools.vue'
import ObjectIcon from '../components/ObjectIcon.vue'
import SortHead from '../components/SortHead.vue'
import ToggleSwitch from '../components/ToggleSwitch.vue'

const object = (id, kind, data = {}) => ({ id, kind, name: `${kind} example`, data, version: 1 })
session.account = { username: 'ana', role: 'admin' }
Object.assign(config, {
  loaded: true,
  objects: [
    object('h4', 'host', { ipv4: '192.0.2.1' }),
    object('h6', 'host', { ipv6: '2001:db8::1' }),
    object('h46', 'host', { ipv4: '192.0.2.1', ipv6: '2001:db8::1' }),
    object('n', 'network', { ipv4: '192.0.2.0/24' }),
    object('r', 'range', { ipv4_from: '192.0.2.1', ipv4_to: '192.0.2.9' }),
    object('d', 'dns_host', { hostname: 'www.example.com' }),
    object('dg', 'dns_group', { hostname: 'www.example.com' }),
    object('g', 'network_group', { members: ['h4'] }),
    object('s', 'service', { protocol: 'tcp', destination: '443' }),
    object('sg', 'service_group', { members: ['s'] }),
  ],
})
const rows = ref(config.objects.map((o) => ({ id: o.id, o, text: o.name, types: [o.kind], sort: { name: o.name } })))
const list = useList(rows)
list.chosen.add('h6')
const actions = [
  { label: 'Edit', icon: Pencil, run() {} },
  { label: 'Delete', icon: Trash2, danger: true, run() {} },
]
const fields = [
  [{ type: 'text', example: 'An example', hint: 'A hint under the field' }, ''],
  [{ type: 'text' }, 'refused', 'the reason of the refusal, in the colour of errors'],
  [
    {
      type: 'select',
      options: [
        ['a', 'One of the options'],
        ['b', 'Another'],
      ],
    },
    'a',
  ],
  [{ type: 'checkbox', hint: 'What it does' }, true],
  [{ type: 'password', generate: true }, 'a password'],
  [{ type: 'refs', of: 'network', label: 'Networks' }, ['h4', 'g']],
  [{ type: 'refs', of: 'service', label: 'Services' }, []],
].map(([field, value, issue], i) => ({ field: { key: 'f' + i, ...field }, value: ref(value), issue }))
</script>

<template>
  <div class="space-y-3 p-3">
    <select :value="theme" class="field" aria-label="Theme" @change="setTheme($event.target.value)">
      <option v-for="x in themes" :key="x.id" :value="x.id">{{ x.name }}</option>
    </select>
    <div class="grid grid-cols-[15.5rem_1fr_36rem] items-start gap-3">
      <nav class="menu">
        <a class="menu-head here" href="#">Dashboard</a>
        <template v-for="g in menu.slice(1, 4)" :key="g.label">
          <button class="menu-head"><component :is="g.icon" class="size-4" />{{ g.label }}</button>
        </template>
        <a class="menu-item current" href="#">The current page</a>
        <a class="menu-item" href="#">Another page</a>
      </nav>
      <div>
        <div class="tabs"><a class="tab on" href="#">Chosen tab</a><a class="tab" href="#">Other tab</a></div>
        <section class="section">
          <ListTools :list="list" :actions="actions">
            <button type="button" class="btn btn-icon"><Plus class="tone-add size-4" />New definition…</button>
          </ListTools>
          <table class="list">
            <thead>
              <tr>
                <th>Actions</th>
                <th>On</th>
                <SortHead :list="list" by="name">Name</SortHead>
                <th>State</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, i) in rows" :key="r.id" :class="{ 'row-off': i === 1, 'row-chosen': i === 2, 'row-over': i === 3 }">
                <td><ActionsMenu :of="r.o.name" :actions="actions" /></td>
                <td><ToggleSwitch :on="i % 2 === 0" :disabled="i === 4" label="switch" /></td>
                <td class="font-semibold">
                  <span class="flex items-center gap-1.5"><ObjectIcon :id="r.id" />{{ r.o.name }}</span>
                </td>
                <td :class="['text-ok', 'text-warn', 'text-err', 'text-fg-muted'][i % 4]">
                  {{ ['Good', 'Warning', 'Error', 'Muted'][i % 4] }}
                </td>
              </tr>
            </tbody>
          </table>
        </section>
        <section class="section mt-3 p-3">
          <FlowCell v-for="a in ['allow', 'drop']" :key="a" :from="['h4', 'n']" :via="['s']" :to="['g', 'd']" :action="a" />
        </section>
      </div>
      <div class="space-y-3">
        <section class="section">
          <h2 class="section-title">A form</h2>
          <form class="grid grid-cols-[9rem_minmax(0,1fr)] gap-x-3 gap-y-2.5 p-4" @submit.prevent>
            <template v-for="f in fields" :key="f.field.key">
              <label class="lbl" :for="f.field.key">{{ f.field.type }}</label>
              <FormField v-model="f.value.value" :field="f.field" :form="{}" :input-id="f.field.key" :issue="f.issue" />
            </template>
            <label class="lbl" for="off">disabled</label>
            <select id="off" class="field" disabled>
              <option>Cannot change</option>
            </select>
          </form>
          <footer class="dialog-foot">
            <button class="btn btn-main">Save</button><button class="btn btn-main" disabled>Busy</button>
            <button class="btn btn-danger">Delete</button><button class="btn">Cancel</button>
          </footer>
        </section>
        <p class="rounded-(--radius) border border-warn bg-warn-soft px-3 py-2 text-fg">A warning over the page</p>
        <p class="rounded-(--radius) border border-err bg-err-soft px-3 py-2 text-fg">An error over the page</p>
        <p class="toast ok">What was done</p>
        <p class="toast err">What was refused</p>
        <LoadingState />
      </div>
    </div>
  </div>
</template>
