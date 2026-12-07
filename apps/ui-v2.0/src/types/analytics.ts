import type { ManagedApp } from './apps'

export interface AnalyticsPoint {
  timestamp: string
  cpuPercent: number
  memoryPercent: number
  storagePercent: number
  networkSentPerSecond: number
  networkReceivedPerSecond: number
  availability: {
    system: boolean
    storage: boolean
    applications: boolean
  }
}

export interface AnalyticsSample {
  source: 'live-session'
  refreshedAt: string
  warnings: string[]
  availability: AnalyticsPoint['availability']
  point: AnalyticsPoint
  storageUsedBytes: number
  storageTotalBytes: number
  runningApps: number
  installedApps: number
  topApps: ManagedApp[]
}
