import type { NavigationItem } from '@/types/dashboard'

export const primaryNavigation: NavigationItem[] = [
  { label: 'Dashboard', icon: 'dashboard', href: '/ui-v2/#/' },
  { label: 'File Manager', icon: 'files', href: '/ui-v2/#/files' },
  { label: 'Storage', icon: 'storage', href: '/ui-v2/#/storage' },
  { label: 'Apps', icon: 'apps', href: '/ui-v2/#/apps' },
  { label: 'Analytics', icon: 'analytics', href: '/ui-v2/#/analytics' },
  { label: 'Alerts', icon: 'alert', href: '/ui-v2/#/alerts' },
  { label: 'Terminal & Logs', icon: 'terminal', href: '/ui-v2/#/system' },
]

export const aiNavigation: NavigationItem[] = [
  { label: '6D AI Security', icon: 'security', href: '/ui-v2/#/security' },
  { label: '6D AI Network', icon: 'network', href: '/ui-v2/#/network' },
  { label: '6D AI Store', icon: 'apps', href: '/ui-v2/#/store' },
  { label: '6D AI Marketplace', icon: 'marketplace', href: '/ui-v2/#/marketplace' },
  { label: '6D AI Connect', icon: 'network', href: '/ui-v2/#/connect' },
]
