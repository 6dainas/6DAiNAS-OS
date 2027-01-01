export type IconName =
  | 'activity'
  | 'admin'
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
  | 'terminal'
  | 'time'
  | 'users'

export interface NavigationItem {
  label: string
  icon: IconName
  href?: string
  disabled?: boolean
}

export interface Metric {
  id: string
  label: string
  value: string
  detail: string
  available: boolean
  icon: IconName
  tone: 'blue' | 'green' | 'amber' | 'violet' | 'cyan'
  trend?: string
  chart?: number[]
}

export interface HealthCheck {
  /** What is measured. The texts are translated, so the code never reads it from them. */
  topic: 'apps' | 'temperature' | 'memory' | 'storage'
  /** The whole finding in one line, as "Needs attention" lists it. */
  label: string
  /** What is checked and its reading, for the health card's two columns. */
  name?: string
  value?: string
  healthy: boolean
  available: boolean
}

export interface StorageDisk {
  id: string
  name: string
  type: string
  capacity: string
  used: string
  healthy?: boolean
}

export interface FavoriteApp {
  id: string
  name: string
  iconUrl?: string
  fallback: string
  color: string
  status?: string
  url?: string
}

export interface Insight {
  id: string
  title: string
  description: string
  action: string
  /** It asks for something to be done, so it is listed under Needs attention. */
  needsReview?: boolean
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
  source: 'live' | 'mock'
  refreshedAt: string
  warnings: string[]
  userName: string
  notificationCount: number
  /** Empty when the NAS does not report it. */
  version: string
  metrics: Metric[]
  health: {
    status: string
    score: number | null
    complete: boolean
    checks: HealthCheck[]
  }
  storage: {
    available: boolean
    used: string
    total: string
    percent: number
    poolName: string
    disks: StorageDisk[]
  }
  favoriteAppsAvailable: boolean
  favoriteApps: FavoriteApp[]
  insights: Insight[]
  quickActions: QuickAction[]
  systemInsights: SystemInsight[]
  /** Empty when the NAS does not report it. */
  uptime: string
  lanAddress: string
}
