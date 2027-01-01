import { ApiError, apiRequest } from './http'
import { appsService } from './apps'
import { volumeUsedBytes, type VolumeSizes } from './volume-usage'
import type { AnalyticsSample } from '@/types/analytics'
import { t } from '@/i18n'

interface ApiEnvelope<T> { data: T }
interface NetworkCounter { bytesSent?: number; bytesRecv?: number; state?: string; time?: number }
interface Utilization {
  cpu?: { percent?: number | number[] }
  mem?: { usedPercent?: number }
  net?: NetworkCounter[]
  sys_disk?: { size?: number; used?: number }
}
interface StorageGroup { children?: VolumeSizes[] }
interface CounterSample { sent: number; received: number; timestamp: number }

function numeric(value: unknown): number {
  const number = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(number) ? number : 0
}

function unwrap<T>(result: PromiseSettledResult<T>, label: string, warnings: string[], fallback: T): T {
  if (result.status === 'fulfilled') return result.value
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  warnings.push(t('{label} is temporarily unavailable.', { label }))
  return fallback
}

export class LiveAnalyticsService {
  private previousNetwork?: CounterSample

  async getSample(): Promise<AnalyticsSample> {
    const results = await Promise.allSettled([
      apiRequest<ApiEnvelope<Utilization>>('/v1/sys/utilization'),
      apiRequest<ApiEnvelope<StorageGroup[]>>('/v1/storage?system=show'),
      appsService.getSnapshot(),
    ] as const)
    const warnings: string[] = []
    const systemAvailable = results[0].status === 'fulfilled'
    const storageAvailable = results[1].status === 'fulfilled'
    const utilization = unwrap(results[0], t('System metrics'), warnings, { data: {} }).data
    const storage = unwrap(results[1], t('Storage metrics'), warnings, { data: [] }).data ?? []
    const apps = unwrap(results[2], t('Application metrics'), warnings, {
      source: 'live' as const, refreshedAt: new Date().toISOString(), warnings: [], apps: [],
      installedCount: 0, runningCount: 0, updateCount: 0, attentionCount: 0, resourceWatchCount: 0,
    })
    warnings.push(...apps.warnings)
    const applicationsAvailable = results[2].status === 'fulfilled' && apps.warnings.length === 0
    const availability = {
      system: systemAvailable,
      storage: storageAvailable,
      applications: applicationsAvailable,
    }

    const volumes = storage.flatMap((group) => group.children ?? [])
    const storageTotalBytes = volumes.reduce((sum, volume) => sum + numeric(volume.size), 0)
      || numeric(utilization.sys_disk?.size)
    const storageUsedBytes = volumes.reduce((sum, volume) => sum + volumeUsedBytes(volume), 0)
      || numeric(utilization.sys_disk?.used)
    const activeNetworks = (utilization.net ?? []).filter((network) => network.state === 'up')
    const counters = activeNetworks.reduce<CounterSample>((total, network) => ({
      sent: total.sent + numeric(network.bytesSent),
      received: total.received + numeric(network.bytesRecv),
      timestamp: Math.max(total.timestamp, numeric(network.time)),
    }), { sent: 0, received: 0, timestamp: 0 })
    let sentRate = 0
    let receivedRate = 0
    if (systemAvailable && this.previousNetwork && counters.timestamp > this.previousNetwork.timestamp) {
      const seconds = counters.timestamp - this.previousNetwork.timestamp
      sentRate = Math.max(0, (counters.sent - this.previousNetwork.sent) / seconds)
      receivedRate = Math.max(0, (counters.received - this.previousNetwork.received) / seconds)
    }
    if (systemAvailable) this.previousNetwork = counters
    const cpu = Array.isArray(utilization.cpu?.percent)
      ? numeric(utilization.cpu?.percent[0]) : numeric(utilization.cpu?.percent)

    return {
      source: 'live-session', refreshedAt: new Date().toISOString(), warnings,
      availability,
      point: {
        timestamp: new Date().toISOString(), cpuPercent: cpu,
        memoryPercent: numeric(utilization.mem?.usedPercent),
        storagePercent: storageTotalBytes > 0 ? storageUsedBytes / storageTotalBytes * 100 : 0,
        networkSentPerSecond: sentRate, networkReceivedPerSecond: receivedRate,
        availability,
      },
      storageUsedBytes, storageTotalBytes,
      runningApps: apps.runningCount, installedApps: apps.installedCount,
      topApps: [...(applicationsAvailable ? apps.apps : [])]
        .filter((app) => app.memoryBytes > 0 || app.cpuPercent > 0)
        .sort((left, right) => right.memoryBytes - left.memoryBytes || right.cpuPercent - left.cpuPercent)
        .slice(0, 6),
    }
  }
}

export const analyticsService = new LiveAnalyticsService()
