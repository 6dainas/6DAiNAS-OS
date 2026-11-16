import { ApiError, apiRequest } from './http'
import type { AppLifecycleAction, AppsSnapshot, ManagedApp } from '@/types/apps'

interface ApiEnvelope<T> {
  success?: number
  message?: string
  data: T
}

interface AppGridItem {
  app_type?: string
  author_type?: string
  icon?: string
  hostname?: string
  index?: string
  name?: string
  port?: string
  scheme?: string
  status?: string
  title?: Record<string, string>
}

interface CpuUsage {
  total_usage?: number
}

interface CpuStats {
  cpu_usage?: CpuUsage
  online_cpus?: number
  system_cpu_usage?: number
}

interface MemoryStats {
  usage?: number
  limit?: number
}

interface ContainerStats {
  id?: string
  name?: string
  cpu_stats?: CpuStats
  memory_stats?: MemoryStats
}

interface UsageItem {
  title?: string
  data?: ContainerStats
  previous?: ContainerStats
}

interface UpgradableApp {
  icon?: string
  status?: string
  store_app_id?: string
  title?: string
  version?: string
}

export interface AppsService {
  getSnapshot(): Promise<AppsSnapshot>
  setLifecycle(id: string, action: AppLifecycleAction): Promise<void>
  updateApp(id: string): Promise<void>
  getLogs(id: string, lines?: number): Promise<string>
  checkHealth(id: string): Promise<boolean>
}

function numeric(value: unknown): number {
  const number = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(number) ? number : 0
}

function localizedTitle(item: AppGridItem): string {
  const title = item.title ?? {}
  return title.en_us || title.en_US || Object.values(title).find(Boolean) || item.name || 'Application'
}

function safeIconUrl(icon?: string): string | undefined {
  if (!icon || icon.startsWith('/DATA/') || icon.startsWith('/mnt/')) return undefined
  if (icon.startsWith('https://') || icon.startsWith('http://') || icon.startsWith('/')) return icon
  return undefined
}

function launchUrl(item: AppGridItem): string | undefined {
  if (!item.port) return undefined
  const scheme = item.scheme === 'https' ? 'https' : 'http'
  const hostname = item.hostname || window.location.hostname
  const index = item.index?.startsWith('/') ? item.index : `/${item.index || ''}`
  return `${scheme}://${hostname}:${item.port}${index}`
}

function containerName(stats?: ContainerStats, fallback = ''): string {
  return (stats?.name || fallback).replace(/^\//, '')
}

function usageMatches(app: AppGridItem, usage: UsageItem): boolean {
  if (!app.name) return false
  const id = usage.data?.id || ''
  const name = containerName(usage.data, usage.title)
  if (app.app_type === 'container') return id === app.name || name === app.name
  return name === app.name || name.startsWith(`${app.name}-`) || name.startsWith(`${app.name}_`)
}

function cpuPercent(item: UsageItem): number {
  const current = item.data?.cpu_stats
  const previous = item.previous?.cpu_stats
  const cpuDelta = numeric(current?.cpu_usage?.total_usage) - numeric(previous?.cpu_usage?.total_usage)
  const systemDelta = numeric(current?.system_cpu_usage) - numeric(previous?.system_cpu_usage)
  if (cpuDelta <= 0 || systemDelta <= 0) return 0
  return Math.max(0, (cpuDelta / systemDelta) * numeric(current?.online_cpus || 1) * 100)
}

function parseUpdateTitle(value?: string): string {
  if (!value) return ''
  try {
    const parsed = JSON.parse(value) as Record<string, string>
    return parsed.en_us || parsed.en_US || Object.values(parsed).find(Boolean) || value
  } catch {
    return value
  }
}

function unwrapOptional<T>(
  result: PromiseSettledResult<T>,
  label: string,
  warnings: string[],
  fallback: T,
): T {
  if (result.status === 'fulfilled') return result.value
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  warnings.push(`${label} is temporarily unavailable.`)
  return fallback
}

export class LiveAppsService implements AppsService {
  async getSnapshot(): Promise<AppsSnapshot> {
    const [gridResult, usageResult, updatesResult] = await Promise.allSettled([
      apiRequest<{ data?: AppGridItem[] }>('/v2/app_management/web/appgrid'),
      apiRequest<ApiEnvelope<UsageItem[]>>('/v1/container/usage'),
      apiRequest<{ data?: UpgradableApp[] }>('/v2/app_management/apps/upgradable'),
    ] as const)

    if (gridResult.status === 'rejected') throw gridResult.reason

    const warnings: string[] = []
    const grid = gridResult.value.data ?? []
    const usage = unwrapOptional(usageResult, 'Container resource usage', warnings, { data: [] }).data ?? []
    const updates = unwrapOptional(updatesResult, 'Application updates', warnings, { data: [] }).data ?? []
    const updateById = new Map(updates.map((update) => [update.store_app_id || '', update]))

    const apps: ManagedApp[] = grid
      .filter((item): item is AppGridItem & { name: string } => Boolean(item.name))
      .map<ManagedApp>((item) => {
        const matchingUsage = usage.filter((entry) => usageMatches(item, entry))
        const memoryBytes = matchingUsage.reduce((total, entry) => total + numeric(entry.data?.memory_stats?.usage), 0)
        const memoryLimit = matchingUsage.reduce((total, entry) => total + numeric(entry.data?.memory_stats?.limit), 0)
        const update = updateById.get(item.name)
        const name = localizedTitle(item)

        return {
          id: item.name,
          kind: item.app_type === 'v2app' ? 'compose' : 'container',
          name,
          category: item.app_type === 'v2app'
            ? item.author_type === 'official' ? 'Official compose app' : 'Compose app'
            : 'Legacy container',
          status: item.status || 'unknown',
          iconUrl: safeIconUrl(item.icon || update?.icon),
          launchUrl: launchUrl(item),
          cpuPercent: matchingUsage.reduce((total, entry) => total + cpuPercent(entry), 0),
          memoryBytes,
          memoryPercent: memoryLimit > 0 ? (memoryBytes / memoryLimit) * 100 : 0,
          updateAvailable: Boolean(update),
          updateVersion: update?.version,
          canManage: item.app_type === 'v2app',
        }
      })
      .sort((left, right) => left.name.localeCompare(right.name))

    const updateNames = new Set(updates.map((update) => parseUpdateTitle(update.title).toLocaleLowerCase()))
    for (const app of apps) {
      if (!app.updateAvailable && updateNames.has(app.name.toLocaleLowerCase())) app.updateAvailable = true
    }

    return {
      source: 'live',
      refreshedAt: new Date().toISOString(),
      warnings,
      apps,
      installedCount: apps.length,
      runningCount: apps.filter((app) => app.status === 'running').length,
      updateCount: apps.filter((app) => app.updateAvailable).length,
      attentionCount: apps.filter((app) => ['created', 'restarting', 'dead', 'unknown'].includes(app.status)).length,
      resourceWatchCount: apps.filter((app) => app.cpuPercent >= 80 || app.memoryPercent >= 80).length,
    }
  }

  async setLifecycle(id: string, action: AppLifecycleAction): Promise<void> {
    await apiRequest(`/v2/app_management/compose/${encodeURIComponent(id)}/status`, {
      method: 'PUT',
      body: JSON.stringify(action),
    })
  }

  async updateApp(id: string): Promise<void> {
    await apiRequest(`/v2/app_management/compose/${encodeURIComponent(id)}`, { method: 'PATCH' })
  }

  async getLogs(id: string, lines = 200): Promise<string> {
    const response = await apiRequest<{ data?: string }>(
      `/v2/app_management/compose/${encodeURIComponent(id)}/logs?lines=${Math.max(1, Math.min(lines, 2000))}`,
    )
    return response.data || 'No logs were returned.'
  }

  async checkHealth(id: string): Promise<boolean> {
    try {
      await apiRequest(`/v2/app_management/compose/${encodeURIComponent(id)}/healthcheck`)
      return true
    } catch (error) {
      if (error instanceof ApiError && error.status === 503) return false
      throw error
    }
  }
}

export const appsService: AppsService = new LiveAppsService()
