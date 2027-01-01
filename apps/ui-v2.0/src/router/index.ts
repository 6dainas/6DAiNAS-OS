import { createRouter, createWebHashHistory } from 'vue-router'
import { tokenStore } from '@/services/token-store'
import { setupGuard } from './setup-guard'
import DashboardPage from '@/views/DashboardPage.vue'

const LoginPage = () => import('@/views/LoginPage.vue')
const WelcomePage = () => import('@/views/WelcomePage.vue')
const SettingsPage = () => import('@/views/SettingsPage.vue')
const AppsPage = () => import('@/views/AppsPage.vue')
const AlertsPage = () => import('@/views/AlertsPage.vue')
const AnalyticsPage = () => import('@/views/AnalyticsPage.vue')
const NetworkPage = () => import('@/views/NetworkPage.vue')
const SecurityPage = () => import('@/views/SecurityPage.vue')
const StorePage = () => import('@/views/StorePage.vue')
const MarketplacePage = () => import('@/views/MarketplacePage.vue')
const ConnectPage = () => import('@/views/ConnectPage.vue')
const FilesPage = () => import('@/views/FilesPage.vue')
const SystemPage = () => import('@/views/SystemPage.vue')
const AuditPage = () => import('@/views/AuditPage.vue')
const AdminOverviewPage = () => import('@/views/AdminOverviewPage.vue')
const UsersPage = () => import('@/views/UsersPage.vue')
const InvitationsPage = () => import('@/views/InvitationsPage.vue')
const RolesPage = () => import('@/views/RolesPage.vue')
const SessionsPage = () => import('@/views/SessionsPage.vue')
const InvitePage = () => import('@/views/InvitePage.vue')
const StoragePage = () => import('@/views/StoragePage.vue')

const router = createRouter({
  history: createWebHashHistory('/ui-v2/'),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: LoginPage,
      meta: { public: true, shell: false },
    },
    {
      path: '/welcome',
      name: 'welcome',
      component: WelcomePage,
      meta: { public: true, shell: false },
    },
    {
      path: '/invite/:token',
      name: 'invite',
      component: InvitePage,
      meta: { public: true, shell: false },
    },
    {
      path: '/',
      name: 'dashboard',
      component: DashboardPage,
      // everyone: members and guests have this page too.
      meta: { requiresAuth: true, shell: true, everyone: true },
    },
    {
      path: '/settings',
      name: 'settings',
      component: SettingsPage,
      meta: { requiresAuth: true, shell: true, everyone: true },
    },
    {
      path: '/apps',
      name: 'apps',
      component: AppsPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/files',
      name: 'files',
      component: FilesPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/storage',
      name: 'storage',
      component: StoragePage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/alerts',
      name: 'alerts',
      component: AlertsPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/analytics',
      name: 'analytics',
      component: AnalyticsPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/network',
      name: 'network',
      component: NetworkPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/security',
      name: 'security',
      component: SecurityPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/store',
      name: 'store',
      component: StorePage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/marketplace',
      name: 'marketplace',
      component: MarketplacePage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/connect',
      name: 'connect',
      component: ConnectPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/system',
      name: 'system',
      component: SystemPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/admin',
      name: 'admin',
      component: AdminOverviewPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/admin/users',
      name: 'users',
      component: UsersPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/admin/invitations',
      name: 'invitations',
      component: InvitationsPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/admin/roles',
      name: 'roles',
      component: RolesPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/admin/sessions',
      name: 'sessions',
      component: SessionsPage,
      meta: { requiresAuth: true, shell: true },
    },
    {
      path: '/admin/audit',
      name: 'audit',
      component: AuditPage,
      meta: { requiresAuth: true, shell: true },
    },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

// First-run setup runs before the sign-in guard (see setup-guard.ts).
router.beforeEach((to) => setupGuard(to))

router.beforeEach((to) => {
  const authenticated = tokenStore.hasSession()
  if (to.meta.requiresAuth && !authenticated) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  if (to.name === 'login' && authenticated) return { name: 'dashboard' }
  return true
})

export default router
