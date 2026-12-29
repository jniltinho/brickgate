import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import './index.css'
import './themes'
import App from './App.vue'
import { mayLeave } from './panel'
import AccountsPage from './pages/AccountsPage.vue'
import BackupsPage from './pages/BackupsPage.vue'
import CapturePage from './pages/CapturePage.vue'
import CertificatePage from './pages/CertificatePage.vue'
import ChangelogPage from './pages/ChangelogPage.vue'
import OpenVPNConnectionsPage from './pages/OpenVPNConnectionsPage.vue'
import DashboardPage from './pages/DashboardPage.vue'
import DefinitionsPage from './pages/DefinitionsPage.vue'
import EventsPage from './pages/EventsPage.vue'
import ImportPage from './pages/ImportPage.vue'
import HardwarePage from './pages/HardwarePage.vue'
import IPSChangedPage from './pages/IPSChangedPage.vue'
import IPSEventsPage from './pages/IPSEventsPage.vue'
import IPSPage from './pages/IPSPage.vue'
import IPSPatternsPage from './pages/IPSPatternsPage.vue'
import LeasesPage from './pages/LeasesPage.vue'
import ListPage from './pages/ListPage.vue'
import LiveLogPage from './pages/LiveLogPage.vue'
import OverviewPage from './pages/OverviewPage.vue'
import SearchLogPage from './pages/SearchLogPage.vue'
import SettingsPage from './pages/SettingsPage.vue'
import TokensPage from './pages/TokensPage.vue'
import UpdatesPage from './pages/UpdatesPage.vue'
import UsageFlowsPage from './pages/UsageFlowsPage.vue'
import UsageHistoryPage from './pages/UsageHistoryPage.vue'
import UsageHostPage from './pages/UsageHostPage.vue'
import UsagePage from './pages/UsagePage.vue'
import WireGuardDevicesPage from './pages/WireGuardDevicesPage.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', component: DashboardPage },
    { path: '/management/updates', component: UpdatesPage },
    { path: '/management/changelog', component: ChangelogPage },
    { path: '/management/access-log', component: EventsPage },
    { path: '/management/backups', component: BackupsPage },
    { path: '/management/import', component: ImportPage },
    { path: '/management/certificate', component: CertificatePage },
    { path: '/management/api', component: TokensPage },
    { path: '/definitions/users', component: AccountsPage },
    { path: '/site-to-site/ipsec', component: ListPage, props: { kind: 'ipsec_connection' } },
    { path: '/site-to-site/openvpn', component: ListPage, props: { kind: 'vpn_site' } },
    { path: '/site-to-site/wireguard', component: ListPage, props: { kind: 'wireguard_site' } },
    { path: '/remote-access/profiles', component: ListPage, props: { kind: 'vpn_profile' } },
    { path: '/remote-access/connections', component: OpenVPNConnectionsPage },
    { path: '/remote-access/settings', component: SettingsPage, props: { kind: 'vpn' } },
    { path: '/remote-access/wireguard', component: WireGuardDevicesPage },
    { path: '/remote-access/wireguard-settings', component: SettingsPage, props: { kind: 'wireguard' } },
    { path: '/management/system', component: SettingsPage, props: { kind: 'organization' } },
    { path: '/management/hostname', component: SettingsPage, props: { kind: 'hostname' } },
    { path: '/management/time', component: SettingsPage, props: { kind: 'time' } },
    { path: '/management/console', component: SettingsPage, props: { kind: 'console' } },
    { path: '/management/themes', component: SettingsPage, props: { kind: 'themes' } },
    { path: '/management/notifications', component: SettingsPage, props: { kind: 'notifications' } },
    { path: '/management/notifications/told', component: SettingsPage, props: { kind: 'told' } },
    { path: '/logs/remote', component: SettingsPage, props: { kind: 'remotelog' } },
    { path: '/management/shell', component: SettingsPage, props: { kind: 'shell' } },
    { path: '/protection/firewall/icmp', component: SettingsPage, props: { kind: 'icmp' } },
    { path: '/protection/firewall/advanced', component: SettingsPage, props: { kind: 'advanced' } },
    { path: '/definitions', component: OverviewPage },
    { path: '/definitions/networks', component: DefinitionsPage, props: { of: 'network' } },
    { path: '/definitions/services', component: DefinitionsPage, props: { of: 'service' } },
    { path: '/definitions/time-periods', component: DefinitionsPage, props: { of: 'time' } },
    { path: '/interfaces/interfaces', component: ListPage, props: { kind: 'interface' } },
    { path: '/interfaces/hardware', component: HardwarePage },
    { path: '/interfaces/uplinks', component: SettingsPage, props: { kind: 'uplinks' } },
    { path: '/interfaces/routes', component: ListPage, props: { kind: 'route' } },
    { path: '/support/capture', component: CapturePage },
    { path: '/services/dns', component: SettingsPage, props: { kind: 'dns' } },
    { path: '/services/dns-routes', component: ListPage, props: { kind: 'dns_route' } },
    { path: '/services/dhcp', component: ListPage, props: { kind: 'dhcp_server' } },
    { path: '/services/leases', component: LeasesPage },
    { path: '/services/ntp', component: SettingsPage, props: { kind: 'ntp' } },
    { path: '/protection/firewall/rules', component: ListPage, props: { kind: 'rule' } },
    { path: '/protection/ips', component: IPSPage },
    { path: '/protection/ips/patterns', component: IPSPatternsPage },
    { path: '/protection/ips/changed', component: IPSChangedPage },
    { path: '/protection/ips/exceptions', component: ListPage, props: { kind: 'ips_exception' } },
    { path: '/protection/ips/events', component: IPSEventsPage },
    { path: '/protection/nat/masquerading', component: ListPage, props: { kind: 'masquerading' } },
    { path: '/protection/nat/rules', component: ListPage, props: { kind: 'nat' } },
    { path: '/logs/firewall/live', component: LiveLogPage },
    { path: '/logs/firewall/search', component: SearchLogPage },
    { path: '/reporting/usage', component: UsagePage },
    { path: '/reporting/usage-flows', component: UsageFlowsPage },
    { path: '/reporting/usage-host', component: UsageHostPage },
    { path: '/reporting/usage-history', component: UsageHistoryPage },
    { path: '/reporting/usage-settings', component: SettingsPage, props: { kind: 'usage' } },
    { path: '/:rest(.*)', redirect: '/' },
  ],
})
router.beforeEach((to, from) => to.path === from.path || mayLeave())

if (import.meta.env.DEV && location.pathname === '/components') {
  import('./dev/ComponentsPage.vue').then((page) => createApp(page.default).use(router).mount('#app'))
} else createApp(App).use(router).mount('#app')
