import { ApiError, apiRequest } from './http'
import type { NetworkAdapter, NetworkSnapshot, PublishedService } from '@/types/network'
import { t } from '@/i18n'

interface ApiEnvelope<T> { data: T }
interface AdapterPayload {
  name?: string
  state?: string
  time?: number
  bytesSent?: number
  bytesRecv?: number
  packetsSent?: number
  packetsRecv?: number
  errin?: number
  errout?: number
  dropin?: number
  dropout?: number
}
interface UtilizationPayload { net?: AdapterPayload[] }
interface AppGridItem {
  name?: string
  title?: Record<string, string>
  port?: string
  scheme?: string
  hostname?: string
  index?: string
  status?: string
}
interface CounterSample { timestamp: number; sent: number; received: number }

function numeric(value: unknown): number {
  const number = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(number) ? number : 0
}

function localizedTitle(item: AppGridItem): string {
  const title = item.title ?? {}
  return title.en_us || title.en_US || Object.values(title).find(Boolean) || item.name || t('Application')
}

function validPort(value: unknown): number | undefined {
  const port = Math.round(numeric(value))
  return port >= 1 && port <= 65_535 ? port : undefined
}

function launchUrl(item: AppGridItem, port: number): string {
  const protocol = item.scheme === 'https' ? 'https' : 'http'
  const hostname = item.hostname || window.location.hostname
  const index = item.index?.startsWith('/') ? item.index : `/${item.index || ''}`
  return `${protocol}://${hostname}:${port}${index}`
}

function unwrap<T>(result: PromiseSettledResult<T>, label: string, warnings: string[], fallback: T): T {
  if (result.status === 'fulfilled') return result.value
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  warnings.push(t('{label} is temporarily unavailable.', { label }))
  return fallback
}

export class LiveNetworkService {
  private readonly counters = new Map<string, CounterSample>()

  async getSnapshot(): Promise<NetworkSnapshot> {
    const results = await Promise.allSettled([
      apiRequest<ApiEnvelope<UtilizationPayload>>('/v1/sys/utilization'),
      apiRequest<ApiEnvelope<string | number>>('/v1/gateway/port'),
      apiRequest<{ data?: AppGridItem[] }>('/v2/app_management/web/appgrid'),
    ] as const)
    const availability = {
      counters: results[0].status === 'fulfilled',
      gateway: results[1].status === 'fulfilled',
      applications: results[2].status === 'fulfilled',
    }
    const warnings: string[] = []
    const utilization = unwrap(results[0], t('Network counters'), warnings, { data: {} }).data
    const gatewayPort = validPort(unwrap(results[1], t('Gateway port'), warnings, { data: 0 }).data) ?? 0
    const apps = unwrap(results[2], t('Published application services'), warnings, { data: [] }).data ?? []

    const adapters: NetworkAdapter[] = (utilization.net ?? []).map((adapter, index) => {
      const id = adapter.name || `adapter-${index}`
      const timestamp = numeric(adapter.time)
      const bytesSent = numeric(adapter.bytesSent)
      const bytesReceived = numeric(adapter.bytesRecv)
      const previous = this.counters.get(id)
      const seconds = previous && timestamp > previous.timestamp ? timestamp - previous.timestamp : 0
      const sentPerSecond = seconds ? Math.max(0, (bytesSent - previous!.sent) / seconds) : 0
      const receivedPerSecond = seconds ? Math.max(0, (bytesReceived - previous!.received) / seconds) : 0
      this.counters.set(id, { timestamp, sent: bytesSent, received: bytesReceived })
      return {
        id, name: adapter.name || t('Adapter {index}', { index: index + 1 }), state: adapter.state || 'unknown',
        bytesSent, bytesReceived, packetsSent: numeric(adapter.packetsSent),
        packetsReceived: numeric(adapter.packetsRecv), sentPerSecond, receivedPerSecond,
        errors: numeric(adapter.errin) + numeric(adapter.errout),
        drops: numeric(adapter.dropin) + numeric(adapter.dropout),
      }
    })

    const publishedServices: PublishedService[] = []
    if (gatewayPort) publishedServices.push({
      id: '6dainas-gateway', name: t('6DAiNAS-OS Gateway'), port: gatewayPort,
      protocol: 'HTTP', source: 'gateway', state: 'running',
      launchUrl: `${window.location.protocol}//${window.location.hostname}:${gatewayPort}/`,
    })
    for (const app of apps) {
      const port = validPort(app.port)
      if (!app.name || !port) continue
      publishedServices.push({
        id: `app-${app.name}-${port}`, name: localizedTitle(app), port,
        protocol: app.scheme === 'https' ? 'HTTPS' : 'HTTP', source: 'application',
        state: app.status || 'unknown', launchUrl: launchUrl(app, port),
      })
    }

    const uniqueServices = [...new Map(publishedServices.map((service) => [`${service.port}-${service.protocol}`, service])).values()]
      .sort((left, right) => left.port - right.port)

    return {
      source: 'live', refreshedAt: new Date().toISOString(), warnings, adapters,
      publishedServices: uniqueServices,
      activeAdapterCount: adapters.filter((adapter) => adapter.state === 'up').length,
      totalSentPerSecond: adapters.reduce((sum, adapter) => sum + adapter.sentPerSecond, 0),
      totalReceivedPerSecond: adapters.reduce((sum, adapter) => sum + adapter.receivedPerSecond, 0),
      totalErrors: adapters.reduce((sum, adapter) => sum + adapter.errors, 0),
      totalDrops: adapters.reduce((sum, adapter) => sum + adapter.drops, 0), gatewayPort, availability,
    }
  }
}

export const networkService = new LiveNetworkService()
