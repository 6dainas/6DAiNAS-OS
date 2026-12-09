import type { NavigationItem } from '@/types/dashboard'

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
}

/** The sidebar, in the order and grouping of the UI 2.0 final design. */
export const navigationGroups: NavigationGroup[] = [
  {
    label: 'Workspace',
    items: [
      { label: 'Dashboard', icon: 'dashboard', href: '/ui-v2/#/' },
      { label: 'Files', icon: 'files', href: '/ui-v2/#/files' },
      {
        label: 'Storage',
        icon: 'storage',
        href: '/ui-v2/#/storage',
        // The Storage page's two tabs; the first is the one a plain /storage opens.
        children: [
          { label: 'Storage pools', href: '/ui-v2/#/storage?tab=pools' },
          { label: 'Drives and health', href: '/ui-v2/#/storage?tab=drives' },
        ],
      },
      {
        label: 'Apps',
        icon: 'apps',
        href: '/ui-v2/#/apps',
        children: [
          { label: 'Installed apps', href: '/ui-v2/#/apps' },
          { label: 'App Store', href: '/ui-v2/#/store' },
        ],
      },
    ],
  },
  {
    label: 'Monitor',
    items: [
      { label: 'Analytics', icon: 'analytics', href: '/ui-v2/#/analytics' },
      { label: 'Alerts', icon: 'alert', href: '/ui-v2/#/alerts' },
      { label: 'Logs', icon: 'terminal', href: '/ui-v2/#/system' },
    ],
  },
  {
    label: '6D AI',
    items: [
      { label: 'Security', icon: 'security', href: '/ui-v2/#/security' },
      { label: 'Network', icon: 'network', href: '/ui-v2/#/network' },
      { label: 'Connect', icon: 'network', href: '/ui-v2/#/connect' },
      { label: 'Marketplace', icon: 'marketplace', href: '/ui-v2/#/marketplace' },
    ],
  },
]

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
