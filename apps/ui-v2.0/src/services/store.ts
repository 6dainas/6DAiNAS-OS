import { ApiError, apiRequest } from './http'
import type { InstallValidation, StoreApplication, StoreCategory, StoreSnapshot } from '@/types/store'

interface ApiEnvelope<T> { data: T; message?: string }
interface CategoryPayload { id?: number; name?: string; description?: string; count?: number }
interface StoreMetadata { id?: number; url?: string }
interface CatalogInfo {
  store_app_id?: string
  title?: Record<string, string>
  tagline?: Record<string, string>
  description?: Record<string, string>
  icon?: string
  thumbnail?: string
  developer?: string
  author?: string
  category?: string
  architectures?: string[]
}
interface CatalogPayload { installed?: string[]; list?: Record<string, CatalogInfo> }
interface HardwarePayload { arch?: string }

function localized(value?: Record<string, string>): string {
  if (!value) return ''
  return value.en_US || value.en_us || value.en_GB || Object.values(value).find(Boolean) || ''
}

function safeAssetUrl(value?: string): string | undefined {
  if (!value) return undefined
  try {
    const url = new URL(value, window.location.origin)
    if (url.protocol === 'https:' || url.origin === window.location.origin) return url.href
  } catch { /* ignore invalid catalog assets */ }
  return undefined
}

function unwrap<T>(result: PromiseSettledResult<T>, label: string, warnings: string[], fallback: T): T {
  if (result.status === 'fulfilled') return result.value
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  warnings.push(`${label} is temporarily unavailable.`)
  return fallback
}

export class LiveStoreService {
  async getSnapshot(category = 'AI'): Promise<StoreSnapshot> {
    const catalogPath = category && category !== 'All'
      ? `/v2/app_management/apps?category=${encodeURIComponent(category)}`
      : '/v2/app_management/apps'
    const results = await Promise.allSettled([
      apiRequest<ApiEnvelope<CategoryPayload[]>>('/v2/app_management/categories'),
      apiRequest<ApiEnvelope<CatalogPayload>>(catalogPath),
      apiRequest<ApiEnvelope<StoreMetadata[]>>('/v2/app_management/appstore'),
      apiRequest<ApiEnvelope<HardwarePayload>>('/v1/sys/hardware'),
    ] as const)
    const availability = {
      categories: results[0].status === 'fulfilled',
      catalog: results[1].status === 'fulfilled',
      stores: results[2].status === 'fulfilled',
      hardware: results[3].status === 'fulfilled',
    }
    const warnings: string[] = []
    const categoriesPayload = unwrap(results[0], 'Catalog categories', warnings, { data: [] }).data ?? []
    const catalog = unwrap(results[1], 'AI application catalog', warnings, { data: {} }).data
    const stores = unwrap(results[2], 'Registered app stores', warnings, { data: [] }).data ?? []
    const hardware = unwrap(results[3], 'Host architecture', warnings, { data: {} }).data
    const installed = new Set(catalog.installed ?? [])

    const apps: StoreApplication[] = Object.entries(catalog.list ?? {}).map(([id, app]) => ({
      id: app.store_app_id || id,
      title: localized(app.title) || id,
      tagline: localized(app.tagline) || 'No catalog tagline was provided.',
      description: localized(app.description) || 'No catalog description was provided.',
      iconUrl: safeAssetUrl(app.icon), thumbnailUrl: safeAssetUrl(app.thumbnail),
      developer: app.developer || 'Not reported', author: app.author || 'Not reported',
      category: app.category || 'AI', architectures: app.architectures ?? [], installed: installed.has(id),
    })).sort((left, right) => Number(right.installed) - Number(left.installed) || left.title.localeCompare(right.title))

    const categories: StoreCategory[] = categoriesPayload.map((category, index) => ({
      id: category.id ?? index, name: category.name || `Category ${index + 1}`,
      description: category.description || '', count: category.count ?? 0,
    }))

    return {
      source: 'registered-catalogs', refreshedAt: new Date().toISOString(), warnings, apps, categories,
      registeredStoreCount: stores.length, installedCount: apps.filter((app) => app.installed).length,
      hostArchitecture: hardware.arch || 'Unknown', availability,
    }
  }

  async validateInstall(appId: string): Promise<InstallValidation> {
    const yaml = await apiRequest<string>(`/v2/app_management/apps/${encodeURIComponent(appId)}/compose`, {
      headers: { Accept: 'application/yaml' },
    })
    if (typeof yaml !== 'string' || !yaml.trim()) throw new Error('The registered catalog did not return Compose YAML.')
    const response = await apiRequest<{ message?: string }>(
      '/v2/app_management/compose?dry_run=true&check_port_conflict=true',
      { method: 'POST', headers: { 'Content-Type': 'application/yaml' }, body: yaml, timeoutMs: 30_000 },
    )
    return { appId, yaml, message: response.message || 'Compose validation succeeded.' }
  }

  async install(validation: InstallValidation): Promise<string> {
    const response = await apiRequest<{ message?: string }>(
      '/v2/app_management/compose?check_port_conflict=true',
      { method: 'POST', headers: { 'Content-Type': 'application/yaml' }, body: validation.yaml, timeoutMs: 30_000 },
    )
    return response.message || 'Application installation started.'
  }
}

export const storeService = new LiveStoreService()
