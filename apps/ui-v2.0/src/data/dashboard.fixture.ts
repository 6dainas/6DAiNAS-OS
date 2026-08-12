import type { DashboardSnapshot, NavigationItem } from '@/types/dashboard'
import immichIcon from '../../../../services/app-store-api/Apps/Immich/icon.png'
import jellyfinIcon from '../../../../services/app-store-api/Apps/Jellyfin/icon.png'
import openWebUiIcon from '../../../../services/app-store-api/Apps/OpenWebUI/icon.png'
import portainerIcon from '../../../../services/app-store-api/Apps/Portainer/icon.png'
import qbittorrentIcon from '../../../../services/app-store-api/Apps/qBittorrent/icon.png'
import syncthingIcon from '../../../../services/app-store-api/Apps/Syncthing/icon.png'
import filesIcon from '../../../ui/src/assets/img/app/files.svg'

export const primaryNavigation: NavigationItem[] = [
  { label: 'Dashboard', icon: 'dashboard', active: true },
  { label: 'Analytics', icon: 'analytics' },
  { label: 'Alerts', icon: 'alert' },
]

export const aiNavigation: NavigationItem[] = [
  { label: '6D AI Store', icon: 'apps' },
  { label: '6D AI Marketplace', icon: 'marketplace' },
  { label: '6D AI Connect', icon: 'network' },
]

export const dashboardFixture: DashboardSnapshot = {
  userName: 'Admin',
  metrics: [
    {
      id: 'cpu',
      label: 'CPU',
      value: '18%',
      detail: '2.1 GHz / 12 cores',
      icon: 'cpu',
      tone: 'blue',
      chart: [18, 12, 24, 16, 28, 18, 14, 13, 9, 18, 21, 13, 17, 12],
    },
    {
      id: 'ram',
      label: 'RAM',
      value: '42%',
      detail: '13.4 GB / 32 GB',
      icon: 'memory',
      tone: 'green',
      chart: [12, 21, 15, 25, 14, 36, 19, 16, 12, 18, 11, 14, 9, 18],
    },
    {
      id: 'storage',
      label: 'Storage',
      value: '78%',
      detail: '5.56 TB / 7.14 TB',
      icon: 'storage',
      tone: 'amber',
      chart: [13, 21, 16, 25, 20, 29, 21, 18, 22, 14, 23, 24, 12, 15],
    },
    {
      id: 'network',
      label: 'Network',
      value: '↑ 9.6 KB/s',
      detail: '↓ 7.1 KB/s',
      icon: 'network',
      tone: 'violet',
      chart: [10, 17, 26, 17, 23, 15, 19, 13, 16, 28, 12, 18, 13, 20],
    },
    {
      id: 'containers',
      label: 'Containers',
      value: '12',
      detail: 'Running',
      icon: 'containers',
      tone: 'violet',
    },
  ],
  health: {
    status: 'Good',
    score: 92,
    checks: [
      { label: 'All services are running normally', healthy: true },
      { label: 'No critical alerts', healthy: true },
      { label: 'System up to date', healthy: true },
      { label: 'Last backup: Today, 03:15 AM', healthy: true },
    ],
  },
  storage: {
    used: '5.56 TB',
    total: '7.14 TB',
    percent: 78,
    poolName: 'Main Storage Pool',
    disks: [
      { id: 'disk-1', name: 'Disk 1', type: 'HDD · 2.00 TB', capacity: '1.45 TB / 2.00 TB', used: '72%', healthy: true },
      { id: 'disk-2', name: 'Disk 2', type: 'HDD · 2.00 TB', capacity: '1.92 TB / 2.00 TB', used: '96%', healthy: true },
      { id: 'disk-3', name: 'Disk 3', type: 'SSD · 3.14 TB', capacity: '2.19 TB / 3.14 TB', used: '70%', healthy: true },
    ],
  },
  favoriteApps: [
    { id: 'files', name: 'Files', iconUrl: filesIcon, fallback: 'F', color: '#25a9ff' },
    { id: 'jellyfin', name: 'Jellyfin', iconUrl: jellyfinIcon, fallback: 'J', color: '#9d67ff' },
    { id: 'immich', name: 'Immich', iconUrl: immichIcon, fallback: 'I', color: '#ff5b75' },
    { id: 'portainer', name: 'Portainer', iconUrl: portainerIcon, fallback: 'P', color: '#42c9f5' },
    { id: 'openwebui', name: 'Open WebUI', iconUrl: openWebUiIcon, fallback: 'OI', color: '#f2f5fa' },
    { id: 'qbittorrent', name: 'qBittorrent', iconUrl: qbittorrentIcon, fallback: 'qb', color: '#4488da' },
    { id: 'odoo', name: 'Odoo', fallback: 'O', color: '#914978' },
    { id: 'syncthing', name: 'Syncthing', iconUrl: syncthingIcon, fallback: 'S', color: '#19b9d8' },
  ],
  insights: [
    {
      id: 'capacity',
      title: 'Storage almost full',
      description: 'Main Storage Pool will reach 85% capacity in 7 days. Consider cleaning up or adding more storage.',
      action: 'View Details',
      tone: 'violet',
      icon: 'storage',
    },
    {
      id: 'cleanup',
      title: 'Smart cleanup available',
      description: '6D AI found ~12.4 GB of duplicate and unused files that can be safely removed.',
      action: 'Review & Clean',
      tone: 'blue',
      icon: 'brain',
    },
  ],
  quickActions: [
    { label: 'Show storage usage', icon: 'storage' },
    { label: 'Check system health', icon: 'security' },
    { label: 'Find large files', icon: 'files' },
    { label: 'Recommend apps', icon: 'apps' },
  ],
  systemInsights: [
    { title: 'Peak usage time', description: 'Your system is usually busiest between 6 PM – 10 PM.', icon: 'time', tone: 'amber' },
    { title: 'Security status', description: 'Firewall is active and all services are protected.', icon: 'security', tone: 'green' },
  ],
  uptime: '12d 6h 24m',
  lanAddress: '192.168.1.100',
}
