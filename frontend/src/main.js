import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import './index.css'
import './themes'
import App from './App.vue'
import ChangelogPage from './pages/ChangelogPage.vue'
import DashboardPage from './pages/DashboardPage.vue'
import DefinitionsPage from './pages/DefinitionsPage.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: DashboardPage },
    { path: '/management/changelog', component: ChangelogPage },
    { path: '/definitions/networks', component: DefinitionsPage, props: { of: 'network' } },
    { path: '/definitions/services', component: DefinitionsPage, props: { of: 'service' } },
    { path: '/:rest(.*)', redirect: '/' },
  ],
})
createApp(App).use(router).mount('#app')
