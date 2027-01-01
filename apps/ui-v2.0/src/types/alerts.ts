export type AlertSeverity = 'critical' | 'warning' | 'info'
export type AlertCategory = 'applications' | 'storage' | 'system' | 'event'

export interface SystemAlert {
  id: string
  title: string
  message: string
  severity: AlertSeverity
  category: AlertCategory
  timestamp: string
  source: 'stored-event' | 'derived-current'
  dismissible: boolean
}

export interface AlertsSnapshot {
  source: 'live'
  refreshedAt: string
  warnings: string[]
  availability: {
    storedEvents: boolean
    systemMetrics: boolean
    storageMetrics: boolean
    diskHealth: boolean
    applicationStates: boolean
    applicationUpdates: boolean
  }
  countsComplete: boolean
  alerts: SystemAlert[]
  criticalCount: number
  warningCount: number
  infoCount: number
  storedEventCount: number
}
