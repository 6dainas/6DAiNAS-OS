import { ApiError, apiRequest } from './http'
import { websocketOrigin } from './system'
import type { AppContainer, AppLifecycleAction, AppsSnapshot, ManagedApp } from '@/types/apps'
import { t } from '@/i18n'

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
  uninstall(id: string, deleteSettings: boolean): Promise<void>
  getComposeFile(id: string): Promise<string>
  getTips(id: string): Promise<string>
  validateSettings(id: string, yaml: string): Promise<string>
  applySettings(id: string, yaml: string): Promise<string>
  getLogs(id: string, lines?: number): Promise<string>
  checkHealth(id: string): Promise<boolean>
  validateCompose(yaml: string): Promise<string>
  installCompose(yaml: string): Promise<string>
  getContainers(id: string): Promise<AppContainer[]>
  terminalSocketUrl(containerId: string, size: { cols: number; rows: number }): string
  /** Makes an app of a single container and returns the app's id. */
  convertContainer(id: string): Promise<string>
  removeContainer(id: string): Promise<void>
}

/** Client-side ceiling for pasted/uploaded compose files; the backend reads the body unbounded. */
export const MAX_COMPOSE_BYTES = 512 * 1024

export interface ComposeValidationIssues {
  portsInUse: { tcp: string[]; udp: string[] }
  portsOutOfRange: string[]
}

/** A 400 from POST /v2/app_management/compose, with the OpenAPI `ComposeAppValidationErrors` decoded. */
export class ComposeValidationError extends ApiError {
  constructor(message: string, status: number, public readonly issues: ComposeValidationIssues) {
    super(message, status)
    this.name = 'ComposeValidationError'
  }
}

function stringList(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((item) => typeof item === 'string' || typeof item === 'number').map(String) : []
}

export function composeIssues(payload: unknown): ComposeValidationIssues {
  const data = payload && typeof payload === 'object' && 'data' in payload
    ? (payload as { data?: unknown }).data
    : undefined
  const record = data && typeof data === 'object' ? data as Record<string, unknown> : {}
  const inUse = record.ports_in_use && typeof record.ports_in_use === 'object'
    ? record.ports_in_use as Record<string, unknown>
    : {}
  return {
    portsInUse: { tcp: stringList(inUse.TCP), udp: stringList(inUse.UDP) },
    portsOutOfRange: stringList(record.ports_out_of_range),
  }
}

function composeBytes(yaml: string): number {
  return new TextEncoder().encode(yaml).length
}

function numeric(value: unknown): number {
  const number = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(number) ? number : 0
}

function localizedTitle(item: AppGridItem): string {
  const title = item.title ?? {}
  return title.en_us || title.en_US || Object.values(title).find(Boolean) || item.name || t('Application')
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
  warnings.push(t('{label} is temporarily unavailable.', { label }))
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
    const usage = unwrapOptional(usageResult, t('Container resource usage'), warnings, { data: [] }).data ?? []
    const updates = unwrapOptional(updatesResult, t('Application updates'), warnings, { data: [] }).data ?? []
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
            ? item.author_type === 'official' ? t('Official compose app') : t('Compose app')
            : t('Legacy container'),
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

  /**
   * Uninstalls a compose app. The server deletes the app's settings folder
   * unless told not to, so the choice is always sent, never left to the default.
   */
  async uninstall(id: string, deleteSettings: boolean): Promise<void> {
    await apiRequest(`/v2/app_management/compose/${encodeURIComponent(id)}?delete_config_folder=${deleteSettings ? 'true' : 'false'}`, { method: 'DELETE' })
  }

  async getLogs(id: string, lines = 200): Promise<string> {
    const response = await apiRequest<{ data?: string }>(
      `/v2/app_management/compose/${encodeURIComponent(id)}/logs?lines=${Math.max(1, Math.min(lines, 2000))}`,
    )
    return response.data || t('No logs were returned.')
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

  async getContainers(id: string): Promise<AppContainer[]> {
    const response = await apiRequest<{ data?: { main?: string; containers?: Record<string, { ID?: string; State?: string }> } }>(
      `/v2/app_management/compose/${encodeURIComponent(id)}/containers`,
    )
    return Object.entries(response.data?.containers ?? {})
      .filter(([, item]) => Boolean(item?.ID))
      .map(([service, item]) => ({ id: item.ID!, service, running: item.State === 'running', main: service === response.data?.main }))
      .sort((left, right) => left.service.localeCompare(right.service))
  }

  terminalSocketUrl(containerId: string, size: { cols: number; rows: number }): string {
    const params = new URLSearchParams({ cols: String(size.cols), rows: String(size.rows) })
    return `${websocketOrigin()}/v1/container/${encodeURIComponent(containerId)}/terminal?${params.toString()}`
  }

  /** The server answers once the app runs, or after it put the old container back. */
  async convertContainer(id: string): Promise<string> {
    const response = await apiRequest<{ data?: { name?: string } }>(`/v1/container/${encodeURIComponent(id)}/convert`, { method: 'POST', timeoutMs: 180_000 })
    return response.data?.name ?? ''
  }

  /** Removes the container only: its folders and volumes stay. */
  async removeContainer(id: string): Promise<void> {
    await apiRequest(`/v1/container/${encodeURIComponent(id)}`, { method: 'DELETE', body: JSON.stringify({ delete_config_folder: false }) })
  }

  /** The app's Compose file as the server runs it, with its variables filled in. */
  async getComposeFile(id: string): Promise<string> {
    const response = await apiRequest<unknown>(`/v2/app_management/compose/${encodeURIComponent(id)}`, {
      headers: { Accept: 'application/yaml' },
    })
    if (typeof response !== 'string' || !response.trim()) throw new ApiError(t('The server did not return a Compose file.'), 502)
    return response
  }

  /** The note kept with the app: the owner's own, else the store's, else nothing. */
  async getTips(id: string): Promise<string> {
    const response = await apiRequest<{ data?: { store_info?: { tips?: { custom?: unknown; before_install?: unknown } } } }>(
      `/v2/app_management/compose/${encodeURIComponent(id)}`,
    )
    const tips = response?.data?.store_info?.tips
    if (typeof tips?.custom === 'string' && tips.custom.trim()) return tips.custom.trim()
    const stored = tips?.before_install && typeof tips.before_install === 'object' ? tips.before_install as Record<string, unknown> : {}
    const text = stored.en_us ?? stored.en_US ?? Object.values(stored).find((value) => typeof value === 'string' && value.trim())
    return typeof text === 'string' ? text.trim() : ''
  }

  validateSettings(id: string, yaml: string): Promise<string> {
    return this.sendCompose(`/v2/app_management/compose/${encodeURIComponent(id)}`, 'PUT', yaml, true)
  }

  applySettings(id: string, yaml: string): Promise<string> {
    return this.sendCompose(`/v2/app_management/compose/${encodeURIComponent(id)}`, 'PUT', yaml, false)
  }

  validateCompose(yaml: string): Promise<string> {
    return this.sendCompose('/v2/app_management/compose', 'POST', yaml, true)
  }

  installCompose(yaml: string): Promise<string> {
    return this.sendCompose('/v2/app_management/compose', 'POST', yaml, false)
  }

  /**
   * POST /v2/app_management/compose installs (installComposeApp) and
   * PUT /v2/app_management/compose/{id} changes an installed app
   * (applyComposeAppSettings). Both take the file as YAML, check it first
   * with dry_run, and answer 400 with the same list of port problems.
   */
  private async sendCompose(path: string, method: 'POST' | 'PUT', yaml: string, dryRun: boolean): Promise<string> {
    if (!yaml.trim()) throw new ApiError(t('Paste or upload a Docker Compose file first.'), 400)
    if (composeBytes(yaml) > MAX_COMPOSE_BYTES) {
      throw new ApiError(t('The compose file is larger than {MAX_COMPOSE_BYTES} KiB.', { MAX_COMPOSE_BYTES: MAX_COMPOSE_BYTES / 1024 }), 413)
    }
    const query = new URLSearchParams({ dry_run: String(dryRun), check_port_conflict: 'true' })
    try {
      const response = await apiRequest<{ message?: unknown }>(`${path}?${query.toString()}`, {
        method,
        headers: { 'Content-Type': 'application/yaml' },
        body: yaml,
        timeoutMs: dryRun ? 30_000 : 60_000,
      })
      return response && typeof response.message === 'string' ? response.message : ''
    } catch (error) {
      if (error instanceof ApiError && error.status === 400) {
        throw new ComposeValidationError(error.message, error.status, composeIssues(error.payload))
      }
      throw error
    }
  }
}

export const appsService: AppsService = new LiveAppsService()
