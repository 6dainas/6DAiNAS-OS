export type IconName =
  | 'activity'
  | 'alert'
  | 'analytics'
  | 'apps'
  | 'brain'
  | 'cloud'
  | 'containers'
  | 'cpu'
  | 'dashboard'
  | 'files'
  | 'health'
  | 'marketplace'
  | 'memory'
  | 'network'
  | 'security'
  | 'storage'
  | 'time'

export interface NavigationItem {
  label: string
  icon: IconName
  active?: boolean
}

export interface Metric {
  id: string
  label: string
  value: string
  detail: string
  icon: IconName
  tone: 'blue' | 'green' | 'amber' | 'violet' | 'cyan'
  trend?: string
  chart?: number[]
}

export interface HealthCheck {
  label: string
  healthy: boolean
}

export interface StorageDisk {
  id: string
  name: string
  type: string
  capacity: string
  used: string
  healthy: boolean
}

export interface FavoriteApp {
  id: string
  name: string
  iconUrl?: string
  fallback: string
  color: string
}

export interface Insight {
  id: string
  title: string
  description: string
  action: string
  tone: 'violet' | 'blue'
  icon: IconName
}

export interface QuickAction {
  label: string
  icon: IconName
}

export interface SystemInsight {
  title: string
  description: string
  icon: IconName
  tone: 'amber' | 'green'
}

export interface DashboardSnapshot {
  userName: string
  metrics: Metric[]
  health: {
    status: string
    score: number
    checks: HealthCheck[]
  }
  storage: {
    used: string
    total: string
    percent: number
    poolName: string
    disks: StorageDisk[]
  }
  favoriteApps: FavoriteApp[]
  insights: Insight[]
  quickActions: QuickAction[]
  systemInsights: SystemInsight[]
  uptime: string
  lanAddress: string
}
