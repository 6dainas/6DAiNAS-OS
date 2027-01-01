import type { NavigationItem } from '@/types/dashboard'
import { isAdminRole } from '@/utils/roles'
import { t } from '@/i18n'

export interface NavigationChild {
  label: string
  href: string
}

export interface NavigationEntry extends NavigationItem {
  href: string
  /** Shown as a tree under the entry when the sidebar is expanded. */
  children?: NavigationChild[]
}

export interface NavigationGroup {
  label: string
  items: NavigationEntry[]
  /** Shown only to an administrator. */
  adminOnly?: boolean
}

/** The sidebar, in the order and grouping of the UI 2.0 final design. */
export const navigationGroups: NavigationGroup[] = [
  {
    label: t('Workspace'),
    items: [
      { label: t('Dashboard'), icon: 'dashboard', href: '/ui-v2/#/' },
      { label: t('Files'), icon: 'files', href: '/ui-v2/#/files' },
      {
        label: t('Storage'),
        icon: 'storage',
        href: '/ui-v2/#/storage',
        // The Storage page's two tabs; the first is the one a plain /storage opens.
        children: [
          { label: t('Storage pools'), href: '/ui-v2/#/storage?tab=pools' },
          { label: t('Drives and health'), href: '/ui-v2/#/storage?tab=drives' },
        ],
      },
      {
        label: t('Apps'),
        icon: 'apps',
        href: '/ui-v2/#/apps',
        children: [
          { label: t('Installed apps'), href: '/ui-v2/#/apps' },
          { label: t('App Store'), href: '/ui-v2/#/store' },
        ],
      },
    ],
  },
  {
    label: t('Monitor'),
    items: [
      { label: t('Analytics'), icon: 'analytics', href: '/ui-v2/#/analytics' },
      { label: t('Alerts'), icon: 'alert', href: '/ui-v2/#/alerts' },
      { label: t('Logs'), icon: 'terminal', href: '/ui-v2/#/system' },
    ],
  },
  {
    label: '6D AI',
    items: [
      { label: t('Security'), icon: 'security', href: '/ui-v2/#/security' },
      { label: t('Network'), icon: 'network', href: '/ui-v2/#/network' },
      { label: t('Connect'), icon: 'network', href: '/ui-v2/#/connect' },
      { label: t('Marketplace'), icon: 'marketplace', href: '/ui-v2/#/marketplace' },
    ],
  },
  {
    // The administrator's controls live on tabs of Settings and Logs; this group puts them in reach.
    label: t('Admin'),
    adminOnly: true,
    items: [
      {
        label: t('Users and access'),
        icon: 'users',
        href: '/ui-v2/#/admin',
        children: [
          { label: t('Overview'), href: '/ui-v2/#/admin' },
          { label: t('Users'), href: '/ui-v2/#/admin/users' },
          { label: t('Invitations'), href: '/ui-v2/#/admin/invitations' },
          { label: t('Roles'), href: '/ui-v2/#/admin/roles' },
          { label: t('Sessions'), href: '/ui-v2/#/admin/sessions' },
          { label: t('Audit log'), href: '/ui-v2/#/admin/audit' },
        ],
      },
      {
        label: t('System'),
        icon: 'admin',
        href: '/ui-v2/#/settings?tab=system',
        children: [
          { label: t('Updates and power'), href: '/ui-v2/#/settings?tab=system' },
          { label: t('Port and USB'), href: '/ui-v2/#/settings?tab=general' },
          { label: t('Terminal'), href: '/ui-v2/#/system?tab=terminal' },
        ],
      },
    ],
  },
]

/** What members and guests have. The NAS refuses them the rest. */
const restrictedGroups: NavigationGroup[] = [
  { label: t('Workspace'), items: [{ label: t('Dashboard'), icon: 'dashboard', href: '/ui-v2/#/' }] },
]

/** The sidebar groups this user sees: everything for an owner or admin. Before the role is known, all but the Admin group. */
export function visibleNavigationGroups(role?: string): NavigationGroup[] {
  if (role && !isAdminRole(role)) return restrictedGroups
  const admin = isAdminRole(role)
  return navigationGroups.filter((group) => !group.adminOnly || admin)
}

/** The route path of a sidebar link: '/ui-v2/#/files' gives '/files', and '/ui-v2/#/storage?tab=drives' gives '/storage'. */
export function navigationPath(href: string): string {
  const index = href.indexOf('#')
  const route = index >= 0 ? href.slice(index + 1) || '/' : href
  return route.split('?')[0] || '/'
}

/** The tab a sidebar link opens, if it names one: '/ui-v2/#/storage?tab=drives' gives 'drives'. */
export function navigationTab(href: string): string | undefined {
  const query = href.split('?')[1]
  return query ? new URLSearchParams(query).get('tab') ?? undefined : undefined
}
