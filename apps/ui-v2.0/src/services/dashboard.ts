import { apiRequest, ApiError } from './http'
import { volumeUsedBytes } from './volume-usage'
import type { DashboardSnapshot, FavoriteApp, HealthCheck, Insight, Metric, StorageDisk } from '@/types/dashboard'
import { t } from '@/i18n'

interface ApiEnvelope<T> {
  success?: number
  message?: string
  data: T
}

interface UserPayload {
  username?: string
  nickname?: string
}

interface CpuPayload {
  percent?: number | number[]
  num?: number
  temperature?: number
  model?: string
}

interface MemoryPayload {
  total?: number
  used?: number
  usedPercent?: number
}

interface NetworkPayload {
  name?: string
  bytesSent?: number
  bytesRecv?: number
  state?: string
  time?: number
}

interface DiskStatusPayload {
  size?: number
  used?: number
  avail?: number
  health?: boolean
}

interface UtilizationPayload {
  cpu?: CpuPayload
  mem?: MemoryPayload
  net?: NetworkPayload[]
  sys_disk?: DiskStatusPayload
}

interface StorageVolumePayload {
  uuid?: string
  mount_point?: string
  size?: string | number
  avail?: string | number
  used?: string | number
  type?: string
  path?: string
  drive_name?: string
  label?: string
}

interface StorageGroupPayload {
  disk_name?: string
  size?: number
  path?: string
  type?: string
  children?: StorageVolumePayload[]
}

interface AppGridPayload {
  app_type?: string
  icon?: string
  hostname?: string
  index?: string
  name?: string
  port?: string
  scheme?: string
  status?: string
  title?: Record<string, string>
}

interface NetworkSample {
  sent: number
  received: number
  timestamp: number
}

export interface DashboardService {
  getSnapshot(): Promise<DashboardSnapshot>
}

const appColors = ['#25a9ff', '#9d67ff', '#ff5b75', '#42c9f5', '#55d8a4', '#f0a84b']

function numeric(value: unknown): number {
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(parsed) ? parsed : 0
}

function percent(value: number): number {
  return Math.min(100, Math.max(0, Math.round(value)))
}

function formatBytes(value: number, decimals = 1): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  const unitIndex = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1)
  const scaled = value / (1024 ** unitIndex)
  return `${scaled.toFixed(unitIndex === 0 ? 0 : decimals)} ${units[unitIndex]}`
}

function localizedTitle(app: AppGridPayload): string {
  const title = app.title ?? {}
  return title.en_us || title.en_US || Object.values(title).find(Boolean) || app.name || t('Application')
}

function safeIconUrl(icon?: string): string | undefined {
  if (!icon || icon.startsWith('/DATA/') || icon.startsWith('/mnt/')) return undefined
  if (icon.startsWith('https://') || icon.startsWith('http://') || icon.startsWith('/')) return icon
  return undefined
}

function appUrl(app: AppGridPayload): string | undefined {
  if (!app.port) return undefined
  const scheme = app.scheme === 'https' ? 'https' : 'http'
  const hostname = app.hostname || window.location.hostname
  const index = app.index?.startsWith('/') ? app.index : `/${app.index || ''}`
  return `${scheme}://${hostname}:${app.port}${index}`
}

/** Memory or storage this full is worth a look. The Alerts page warns at the same level, so the two never disagree. */
const USAGE_WARNING_PERCENT = 80

function unwrap<T>(result: PromiseSettledResult<T>, label: string, warnings: string[], fallback: T): T {
  if (result.status === 'fulfilled') return result.value
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  // Members and guests may not read everything; that is no fault to report.
  if (!(result.reason instanceof ApiError && result.reason.status === 403)) warnings.push(t('{label} is temporarily unavailable.', { label }))
  return fallback
}

export class LiveDashboardService implements DashboardService {
  private networkSample?: NetworkSample
  private readonly histories = new Map<string, number[]>()

  private history(id: string, nextValue: number): number[] {
    const values = [...(this.histories.get(id) ?? []), Math.max(0, nextValue)].slice(-18)
    this.histories.set(id, values)
    return values.length > 1 ? values : [nextValue, nextValue]
  }

  private networkRates(networks: NetworkPayload[]): { sent: number; received: number } {
    const active = networks.filter((network) => network.state === 'up')
    const sample = active.reduce<NetworkSample>((total, network) => ({
      sent: total.sent + numeric(network.bytesSent),
      received: total.received + numeric(network.bytesRecv),
      timestamp: Math.max(total.timestamp, numeric(network.time)),
    }), { sent: 0, received: 0, timestamp: 0 })

    let rates = { sent: 0, received: 0 }
    if (this.networkSample && sample.timestamp > this.networkSample.timestamp) {
      const seconds = sample.timestamp - this.networkSample.timestamp
      rates = {
        sent: Math.max(0, (sample.sent - this.networkSample.sent) / seconds),
        received: Math.max(0, (sample.received - this.networkSample.received) / seconds),
      }
    }
    this.networkSample = sample
    return rates
  }

  async getSnapshot(): Promise<DashboardSnapshot> {
    const requests = await Promise.allSettled([
      apiRequest<ApiEnvelope<UserPayload>>('/v1/users/current'),
      apiRequest<ApiEnvelope<UtilizationPayload>>('/v1/sys/utilization'),
      apiRequest<ApiEnvelope<StorageGroupPayload[]>>('/v1/storage?system=show'),
      apiRequest<{ data?: AppGridPayload[] }>('/v2/app_management/web/appgrid'),
      // Not /v1/sys/version: that one asks GitHub for the newest release, and the
      // whole dashboard would wait for it when the internet is slow or down.
      apiRequest<string>('/v1/sys/version/current'),
      apiRequest<unknown>('/v2/users/events'),
    ] as const)

    const warnings: string[] = []
    const availability = {
      profile: requests[0].status === 'fulfilled',
      system: requests[1].status === 'fulfilled',
      storage: requests[2].status === 'fulfilled',
      applications: requests[3].status === 'fulfilled',
      version: requests[4].status === 'fulfilled',
      notifications: requests[5].status === 'fulfilled',
    }
    const user = unwrap(requests[0], t('User profile'), warnings, { data: {} }).data
    const utilization = unwrap(requests[1], t('System metrics'), warnings, { data: {} }).data
    const storageGroups = unwrap(requests[2], t('Storage'), warnings, { data: [] }).data ?? []
    const applications = unwrap(requests[3], t('Applications'), warnings, { data: [] }).data ?? []
    const version = unwrap(requests[4], t('Version status'), warnings, '')
    const eventResponse = unwrap(requests[5], t('Notifications'), warnings, [])

    const cpuValue = Array.isArray(utilization.cpu?.percent)
      ? numeric(utilization.cpu?.percent[0])
      : numeric(utilization.cpu?.percent)
    const memoryPercent = numeric(utilization.mem?.usedPercent)
    const networkRates = this.networkRates(utilization.net ?? [])

    const volumes = storageGroups.flatMap((group) => group.children ?? [])
    const storageTotal = volumes.reduce((total, volume) => total + numeric(volume.size), 0)
      || numeric(utilization.sys_disk?.size)
    const storageUsed = volumes.reduce((total, volume) => total + volumeUsedBytes(volume), 0)
      || numeric(utilization.sys_disk?.used)
    const storagePercent = storageTotal > 0 ? percent((storageUsed / storageTotal) * 100) : 0

    const runningApps = applications.filter((app) => app.status === 'running')
    const unhealthyApps = applications.filter((app) => app.status && !['running', 'exited'].includes(app.status))
    // 0 means the board has no sensor the service can read, not a cold CPU.
    const cpuTemperature = numeric(utilization.cpu?.temperature)
    const cpuCores = t('{num} cores', { num: numeric(utilization.cpu?.num) })
    const metrics: Metric[] = [
      {
        id: 'cpu', label: 'CPU', value: availability.system ? `${percent(cpuValue)}%` : '—',
        detail: availability.system ? (cpuTemperature > 0 ? `${cpuTemperature.toFixed(0)}°C · ${cpuCores}` : cpuCores) : t('Telemetry unavailable'),
        available: availability.system, icon: 'cpu', tone: 'blue',
        chart: availability.system ? this.history('cpu', cpuValue) : undefined,
      },
      {
        id: 'ram', label: t('Memory'), value: availability.system ? `${percent(memoryPercent)}%` : '—',
        detail: availability.system ? t('{used} of {total}', { used: formatBytes(numeric(utilization.mem?.used)), total: formatBytes(numeric(utilization.mem?.total)) }) : t('Telemetry unavailable'),
        available: availability.system, icon: 'memory', tone: 'green',
        chart: availability.system ? this.history('ram', memoryPercent) : undefined,
      },
      {
        id: 'storage', label: t('Storage'), value: availability.storage ? `${storagePercent}%` : '—',
        detail: availability.storage ? t('{storageUsed} of {storageTotal}', { storageUsed: formatBytes(storageUsed), storageTotal: formatBytes(storageTotal) }) : t('Capacity unavailable'),
        available: availability.storage, icon: 'storage', tone: storagePercent >= USAGE_WARNING_PERCENT ? 'amber' : 'blue',
        chart: availability.storage ? this.history('storage', storagePercent) : undefined,
      },
      {
        id: 'network', label: t('Network'), value: availability.system ? `↑ ${formatBytes(networkRates.sent)}/s` : '—',
        detail: availability.system ? `↓ ${formatBytes(networkRates.received)}/s` : t('Counters unavailable'),
        available: availability.system, icon: 'network', tone: 'violet',
        chart: availability.system ? this.history('network', networkRates.sent + networkRates.received) : undefined,
      },
    ]

    const disks: StorageDisk[] = availability.storage ? storageGroups.map((group, index) => {
      const groupVolumes = group.children ?? []
      const total = groupVolumes.reduce((sum, volume) => sum + numeric(volume.size), 0) || numeric(group.size)
      const used = groupVolumes.reduce((sum, volume) => sum + volumeUsedBytes(volume), 0)
      return {
        id: group.path || `disk-${index}`,
        name: group.disk_name || group.path || t('Disk {index}', { index: index + 1 }),
        type: `${(group.type || 'disk').toUpperCase()} · ${formatBytes(total)}`,
        capacity: `${formatBytes(used)} / ${formatBytes(total)}`,
        used: `${total > 0 ? percent((used / total) * 100) : 0}%`,
        healthy: group.disk_name === 'System' ? utilization.sys_disk?.health : undefined,
      }
    }) : []

    const favoriteApps: FavoriteApp[] = (availability.applications ? applications : [])
      .filter((app) => app.status === 'running' || Boolean(app.port))
      .map((app, index) => {
        const name = localizedTitle(app)
        return {
          id: app.name || `app-${index}`,
          name,
          iconUrl: safeIconUrl(app.icon),
          fallback: name.slice(0, 2).toUpperCase(),
          color: appColors[index % appColors.length],
          status: app.status,
          url: appUrl(app),
        }
      })

    const insights: Insight[] = [
      !availability.storage
        ? {
            id: 'capacity', title: t('Storage insight unavailable'),
            description: t('Storage data could not be loaded. Retry before making a capacity decision.'),
            action: t('Data unavailable'), tone: 'violet', icon: 'storage',
          }
        : storagePercent >= USAGE_WARNING_PERCENT
        ? {
            id: 'capacity', title: t('Storage capacity warning'),
            description: t('Storage is {storagePercent}% used. Review large files before capacity becomes critical.', { storagePercent }),
            action: t('Review Storage'), needsReview: true, tone: 'violet', icon: 'storage',
          }
        : {
            id: 'capacity', title: t('Storage capacity is stable'),
            description: t('{storageUsed} remains available across mounted storage.', { storageUsed: formatBytes(storageTotal - storageUsed) }),
            action: t('View Storage'), tone: 'blue', icon: 'storage',
          },
      !availability.applications
        ? {
            id: 'apps', title: t('Application insight unavailable'),
            description: t('Application inventory could not be loaded. No health claim can be made.'),
            action: t('Data unavailable'), tone: 'violet', icon: 'apps',
          }
        : unhealthyApps.length
        ? {
            id: 'apps', title: unhealthyApps.length === 1 ? t('1 app needs attention') : t('{count} apps need attention', { count: unhealthyApps.length }),
            description: t('One or more containers are created, restarting, or reporting an unknown state.'),
            action: t('Review Apps'), needsReview: true, tone: 'violet', icon: 'apps',
          }
        : {
            id: 'apps', title: t('Applications look stable'),
            description: t('{count} containers are currently running. This insight is derived locally.', { count: runningApps.length }),
            action: t('View Apps'), tone: 'blue', icon: 'apps',
          },
    ]

    const checks: HealthCheck[] = [
      availability.applications
        ? unhealthyApps.length
          ? { topic: 'apps', label: unhealthyApps.length === 1 ? t('1 application state needs review') : t('{count} application states need review', { count: unhealthyApps.length }), name: t('Apps'), value: unhealthyApps.length === 1 ? t('1 needs a look') : t('{count} need a look', { count: unhealthyApps.length }), healthy: false, available: true }
          : { topic: 'apps', label: t('Application states are stable'), name: t('Apps'), value: applications.length ? t('{running} of {total} running', { running: runningApps.length, total: applications.length }) : t('None installed'), healthy: true, available: true }
        : { topic: 'apps', label: t('Application states unavailable'), name: t('Apps'), value: t('Did not load'), healthy: false, available: false },
      availability.system && cpuTemperature > 0
        ? { topic: 'temperature', label: t('CPU temperature {cpuTemperature}°C', { cpuTemperature: cpuTemperature.toFixed(0) }), name: t('CPU temperature'), value: `${cpuTemperature.toFixed(0)} °C`, healthy: cpuTemperature < 85, available: true }
        : { topic: 'temperature', label: t('CPU temperature unavailable'), name: t('CPU temperature'), value: availability.system ? t('No sensor') : t('Did not load'), healthy: false, available: false },
      availability.system
        ? { topic: 'memory', label: t('Memory usage {memoryPercent}%', { memoryPercent: percent(memoryPercent) }), name: t('Memory'), value: t('{memoryPercent}% used', { memoryPercent: percent(memoryPercent) }), healthy: memoryPercent < USAGE_WARNING_PERCENT, available: true }
        : { topic: 'memory', label: t('Memory usage unavailable'), name: t('Memory'), value: t('Did not load'), healthy: false, available: false },
      availability.storage
        ? { topic: 'storage', label: t('Storage usage {storagePercent}%', { storagePercent }), name: t('Storage'), value: t('{storagePercent}% used', { storagePercent }), healthy: storagePercent < USAGE_WARNING_PERCENT, available: true }
        : { topic: 'storage', label: t('Storage usage unavailable'), name: t('Storage'), value: t('Did not load'), healthy: false, available: false },
    ]
    const healthComplete = availability.system && availability.storage && availability.applications
    const healthScore = healthComplete
      ? Math.max(0, 100 - checks.filter((check) => check.available && !check.healthy).length * 20)
      : null

    const rawEvents = Array.isArray(eventResponse)
      ? eventResponse
      : typeof eventResponse === 'object' && eventResponse && 'data' in eventResponse && Array.isArray(eventResponse.data)
        ? eventResponse.data
        : []

    return {
      source: 'live',
      refreshedAt: new Date().toISOString(),
      warnings,
      userName: user.nickname || user.username || t('Administrator'),
      notificationCount: rawEvents.length,
      version,
      metrics,
      health: {
        status: healthScore === null ? t('Unavailable') : healthScore >= 90 ? t('Good') : healthScore >= 70 ? t('Attention') : t('Critical'),
        score: healthScore,
        complete: healthComplete,
        checks,
      },
      storage: {
        available: availability.storage,
        used: formatBytes(storageUsed), total: formatBytes(storageTotal), percent: storagePercent,
        poolName: storageGroups.length > 1 ? t('{count} storage devices', { count: storageGroups.length }) : storageGroups[0]?.disk_name || t('Storage'),
        disks,
      },
      favoriteAppsAvailable: availability.applications,
      favoriteApps,
      insights,
      quickActions: [
        { label: t('Show storage usage'), icon: 'storage' },
        { label: t('Check system health'), icon: 'security' },
        { label: t('Find large files'), icon: 'files' },
        { label: t('Recommend apps'), icon: 'apps' },
      ],
      systemInsights: [
        availability.system
          ? { title: t('Live system metrics'), description: t('CPU {cpuValue}% · Memory {memoryPercent}%', { cpuValue: percent(cpuValue), memoryPercent: percent(memoryPercent) }), icon: 'time', tone: 'amber' }
          : { title: t('System metrics unavailable'), description: t('The latest CPU and memory request failed. Retry to restore live telemetry.'), icon: 'alert', tone: 'amber' },
        { title: t('Authenticated session'), description: t('Dashboard requests use the signed-in local gateway session.'), icon: 'security', tone: 'green' },
      ],
      uptime: '',
      lanAddress: window.location.hostname,
    }
  }
}

export const dashboardService: DashboardService = new LiveDashboardService()
