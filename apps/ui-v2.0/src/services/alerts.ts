import { ApiError, apiRequest } from './http'
import type { AlertCategory, AlertsSnapshot, AlertSeverity, SystemAlert } from '@/types/alerts'
import { t } from '@/i18n'

interface ApiEnvelope<T> {
  data: T
}

interface EventProperty {
  name?: string
  value?: string
}

interface StoredEvent {
  event_uuid?: string
  uuid?: string
  sourceID?: string
  source_id?: string
  name?: string
  properties?: string | Record<string, string> | EventProperty[]
  timestamp?: string | number
}

interface Utilization {
  cpu?: { temperature?: number }
  mem?: { usedPercent?: number }
  sys_disk?: { size?: number; used?: number; health?: boolean }
}

interface StorageVolume {
  size?: string | number
  used?: string | number
}

interface StorageGroup {
  children?: StorageVolume[]
}

interface DiskProblem {
  id?: string
  severity?: string
  title?: string
  message?: string
  since?: string
}

interface AppGridItem {
  name?: string
  status?: string
  title?: Record<string, string>
}

interface UpgradableApp {
  store_app_id?: string
  title?: string
  version?: string
}

export interface AlertsService {
  getSnapshot(): Promise<AlertsSnapshot>
  dismiss(id: string): Promise<void>
}

function numeric(value: unknown): number {
  const number = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(number) ? number : 0
}

function properties(value: StoredEvent['properties']): Record<string, string> {
  let parsed: unknown = value
  if (typeof value === 'string') {
    try { parsed = JSON.parse(value) } catch { return {} }
  }
  if (Array.isArray(parsed)) {
    return Object.fromEntries(parsed
      .filter((item): item is EventProperty => Boolean(item && typeof item === 'object'))
      .map((item) => [item.name || '', item.value || ''])
      .filter(([name]) => Boolean(name)))
  }
  if (parsed && typeof parsed === 'object') {
    return Object.fromEntries(Object.entries(parsed).map(([key, entry]) => [key, String(entry ?? '')]))
  }
  return {}
}

function humanize(value: string): string {
  const last = value.split(':').pop() || value
  return last.replace(/[-_]+/g, ' ').replace(/\b\w/g, (letter) => letter.toUpperCase())
}

/** Alerts in the shared format (services/user-service/service/alerts) say how severe they are. */
function eventSeverity(name: string, stated?: string): AlertSeverity {
  if (stated === 'critical' || stated === 'warning') return stated
  if (/error|fail|critical|removed|unhealthy/i.test(name)) return 'critical'
  if (/warning|degraded|raid/i.test(name)) return 'warning'
  return 'info'
}

function eventCategory(source: string, name: string): AlertCategory {
  if (/storage|disk|raid/i.test(`${source}:${name}`)) return 'storage'
  if (/app|container|docker|image/i.test(`${source}:${name}`)) return 'applications'
  return 'event'
}

function eventTimestamp(value: StoredEvent['timestamp']): string {
  if (typeof value === 'string') {
    const parsed = Date.parse(value)
    if (Number.isFinite(parsed)) return new Date(parsed).toISOString()
  }
  const number = numeric(value)
  if (number > 0) return new Date(number < 10_000_000_000 ? number * 1000 : number).toISOString()
  return new Date().toISOString()
}

function eventTitle(event: StoredEvent, propertyMap: Record<string, string>): string {
  const title = propertyMap['casaos-ui:title'] || propertyMap['app:title']
  if (title?.startsWith('{')) {
    try {
      const parsed = JSON.parse(title) as Record<string, string>
      return parsed.en_us || parsed.en_US || Object.values(parsed).find(Boolean) || humanize(event.name || t('Event'))
    } catch { /* fall through */ }
  }
  return title || propertyMap.title || propertyMap['app:name'] || propertyMap['docker:container:name'] || humanize(event.name || t('System event'))
}

function eventMessage(event: StoredEvent, propertyMap: Record<string, string>): string {
  return propertyMap['casaos-ui:message-1']
    || propertyMap.message
    || t('{source} reported {event}.', { source: event.source_id || event.sourceID || t('Local service'), event: humanize(event.name || t('an event')).toLocaleLowerCase() })
}

function appTitle(app: AppGridItem): string {
  return app.title?.en_us || app.title?.en_US || Object.values(app.title ?? {}).find(Boolean) || app.name || t('Application')
}

function updateTitle(update: UpgradableApp): string {
  if (!update.title) return update.store_app_id || t('Application')
  try {
    const parsed = JSON.parse(update.title) as Record<string, string>
    return parsed.en_us || parsed.en_US || Object.values(parsed).find(Boolean) || update.store_app_id || t('Application')
  } catch { return update.title }
}

function unwrap<T>(result: PromiseSettledResult<T>, label: string, warnings: string[], fallback: T): T {
  if (result.status === 'fulfilled') return result.value
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  warnings.push(t('{label} is temporarily unavailable.', { label }))
  return fallback
}

export class LiveAlertsService implements AlertsService {
  async getSnapshot(): Promise<AlertsSnapshot> {
    const results = await Promise.allSettled([
      apiRequest<StoredEvent[]>('/v2/users/events'),
      apiRequest<ApiEnvelope<Utilization>>('/v1/sys/utilization'),
      apiRequest<ApiEnvelope<StorageGroup[]>>('/v1/storage?system=show'),
      apiRequest<{ data?: AppGridItem[] }>('/v2/app_management/web/appgrid'),
      apiRequest<{ data?: UpgradableApp[] }>('/v2/app_management/apps/upgradable'),
      apiRequest<ApiEnvelope<DiskProblem[] | null>>('/v1/disks/health'),
    ] as const)

    const warnings: string[] = []
    const availability = {
      storedEvents: results[0].status === 'fulfilled',
      systemMetrics: results[1].status === 'fulfilled',
      storageMetrics: results[2].status === 'fulfilled',
      diskHealth: results[5].status === 'fulfilled',
      applicationStates: results[3].status === 'fulfilled',
      applicationUpdates: results[4].status === 'fulfilled',
    }
    const events = unwrap(results[0], t('Stored events'), warnings, [])
    const utilization = unwrap(results[1], t('System metrics'), warnings, { data: {} }).data
    const storageGroups = unwrap(results[2], t('Storage metrics'), warnings, { data: [] }).data ?? []
    const apps = unwrap(results[3], t('Application states'), warnings, { data: [] }).data ?? []
    const updates = unwrap(results[4], t('Application updates'), warnings, { data: [] }).data ?? []

    const diskProblems = unwrap(results[5], t('Disk health'), warnings, { data: [] }).data ?? []

    const storedAlerts: SystemAlert[] = events.map((event, index) => {
      const propertyMap = properties(event.properties)
      const id = event.uuid || event.event_uuid || `event-${index}`
      const source = event.source_id || event.sourceID || 'event'
      const name = event.name || 'system:event'
      return {
        id,
        title: eventTitle(event, propertyMap),
        message: eventMessage(event, propertyMap),
        severity: eventSeverity(name, propertyMap.severity),
        category: eventCategory(source, name),
        timestamp: eventTimestamp(event.timestamp),
        source: 'stored-event',
        dismissible: Boolean(event.uuid || event.event_uuid),
      }
    })

    const derived: SystemAlert[] = []
    const timestamp = new Date().toISOString()
    const temperature = numeric(utilization.cpu?.temperature)
    const memoryPercent = numeric(utilization.mem?.usedPercent)
    const volumes = storageGroups.flatMap((group) => group.children ?? [])
    const storageTotal = volumes.reduce((total, volume) => total + numeric(volume.size), 0)
      || numeric(utilization.sys_disk?.size)
    const storageUsed = volumes.reduce((total, volume) => total + numeric(volume.used), 0)
      || numeric(utilization.sys_disk?.used)
    const storagePercent = storageTotal > 0 ? Math.round(storageUsed / storageTotal * 100) : 0

    if (availability.systemMetrics && temperature >= 75) derived.push({
      id: 'current-cpu-temperature', title: t('High CPU temperature'),
      message: t('Current CPU temperature is {temperature}°C. The warning threshold is 75°C.', { temperature: temperature.toFixed(0) }),
      severity: temperature >= 85 ? 'critical' : 'warning', category: 'system', timestamp,
      source: 'derived-current', dismissible: false,
    })
    if (availability.systemMetrics && memoryPercent >= 80) derived.push({
      id: 'current-memory-usage', title: t('High memory usage'),
      message: t('Memory usage is currently {percent}%.', { percent: memoryPercent.toFixed(0) }),
      severity: memoryPercent >= 90 ? 'critical' : 'warning', category: 'system', timestamp,
      source: 'derived-current', dismissible: false,
    })
    if (availability.storageMetrics && storagePercent >= 80) derived.push({
      id: 'current-storage-capacity', title: t('Storage capacity warning'),
      message: t('Mounted storage is currently {percent}% used.', { percent: storagePercent }),
      severity: storagePercent >= 90 ? 'critical' : 'warning', category: 'storage', timestamp,
      source: 'derived-current', dismissible: false,
    })
    for (const problem of diskProblems) derived.push({
      id: problem.id || 'disk-health', title: problem.title || t('Disk needs attention'),
      message: problem.message || t('The scheduled health check found a problem with a disk.'),
      severity: problem.severity === 'critical' ? 'critical' : 'warning', category: 'storage',
      timestamp: eventTimestamp(problem.since), source: 'derived-current', dismissible: false,
    })
    // The same failure without details: only when the check has not named the disk.
    if (availability.systemMetrics && utilization.sys_disk?.health === false && !diskProblems.length) derived.push({
      id: 'current-system-disk-health', title: t('Disk health warning'),
      message: t('A disk reports that it is failing. See Storage, Drives and health.'),
      severity: 'critical', category: 'storage', timestamp, source: 'derived-current', dismissible: false,
    })

    for (const app of (availability.applicationStates ? apps : []).filter((item) => ['restarting', 'dead', 'unknown'].includes(item.status || ''))) {
      derived.push({
        id: `current-app-${app.name || appTitle(app)}`,
        title: t('{app} needs attention', { app: appTitle(app) }),
        message: t('The application is currently reporting the {status} state.', { status: app.status || 'unknown' }),
        severity: app.status === 'dead' ? 'critical' : 'warning', category: 'applications', timestamp,
        source: 'derived-current', dismissible: false,
      })
    }
    for (const update of availability.applicationUpdates ? updates : []) {
      derived.push({
        id: `current-update-${update.store_app_id || updateTitle(update)}`,
        title: t('{update} update available', { update: updateTitle(update) }),
        message: update.version ? t('Version {version} is available from a registered app store.', { version: update.version }) : t('An update is available from a registered app store.'),
        severity: 'info', category: 'applications', timestamp, source: 'derived-current', dismissible: false,
      })
    }

    const alerts = [...derived, ...storedAlerts].sort((left, right) => {
      const rank = { critical: 3, warning: 2, info: 1 }
      return rank[right.severity] - rank[left.severity]
        || Date.parse(right.timestamp) - Date.parse(left.timestamp)
    })

    return {
      source: 'live', refreshedAt: timestamp, warnings, availability,
      countsComplete: Object.values(availability).every(Boolean), alerts,
      criticalCount: alerts.filter((alert) => alert.severity === 'critical').length,
      warningCount: alerts.filter((alert) => alert.severity === 'warning').length,
      infoCount: alerts.filter((alert) => alert.severity === 'info').length,
      storedEventCount: storedAlerts.length,
    }
  }

  async dismiss(id: string): Promise<void> {
    await apiRequest(`/v2/users/event/${encodeURIComponent(id)}`, { method: 'DELETE' })
  }
}

export const alertsService: AlertsService = new LiveAlertsService()
