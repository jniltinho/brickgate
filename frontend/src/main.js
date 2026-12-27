import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import './index.css'
import './themes'
import App from './App.vue'
import ChangelogPage from './pages/ChangelogPage.vue'
import DashboardPage from './pages/DashboardPage.vue'
import DefinitionsPage from './pages/DefinitionsPage.vue'
import HardwarePage from './pages/HardwarePage.vue'
import ListPage from './pages/ListPage.vue'
import OverviewPage from './pages/OverviewPage.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: DashboardPage },
    { path: '/management/changelog', component: ChangelogPage },
    { path: '/definitions', component: OverviewPage },
    { path: '/definitions/networks', component: DefinitionsPage, props: { of: 'network' } },
    { path: '/definitions/services', component: DefinitionsPage, props: { of: 'service' } },
    { path: '/interfaces/interfaces', component: ListPage, props: { kind: 'interface' } },
    { path: '/interfaces/hardware', component: HardwarePage },
    { path: '/interfaces/routes', component: ListPage, props: { kind: 'route' } },
    { path: '/protection/firewall/rules', component: ListPage, props: { kind: 'rule' } },
    { path: '/protection/nat/masquerading', component: ListPage, props: { kind: 'masquerading' } },
    { path: '/protection/nat/rules', component: ListPage, props: { kind: 'nat' } },
    { path: '/:rest(.*)', redirect: '/' },
  ],
})
createApp(App).use(router).mount('#app')
