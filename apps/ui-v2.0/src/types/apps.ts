export type AppKind = 'compose' | 'container'
export type AppStatus = 'running' | 'exited' | 'created' | 'restarting' | 'unknown' | string

export interface ManagedApp {
  id: string
  kind: AppKind
  name: string
  category: string
  status: AppStatus
  iconUrl?: string
  launchUrl?: string
  cpuPercent: number
  memoryBytes: number
  memoryPercent: number
  updateAvailable: boolean
  updateVersion?: string
  canManage: boolean
}

/** One container of an app, as the terminal offers it. */
export interface AppContainer {
  id: string
  service: string
  running: boolean
  main: boolean
}

export interface AppsSnapshot {
  source: 'live'
  refreshedAt: string
  warnings: string[]
  apps: ManagedApp[]
  installedCount: number
  runningCount: number
  updateCount: number
  attentionCount: number
  resourceWatchCount: number
}

export type AppLifecycleAction = 'start' | 'restart' | 'stop'
