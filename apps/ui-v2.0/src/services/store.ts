import { ApiError, apiRequest } from './http'
import { ComposeValidationError, composeIssues } from './apps'
import type { InstallValidation, StoreApplication, StoreCategory, StoreSnapshot, StoreSource } from '@/types/store'
import { t } from '@/i18n'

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

/** A short name for a source: owner/repository for GitHub, else the host. */
function sourceLabel(value: string): string {
  try {
    const url = new URL(value)
    const repository = url.hostname === 'github.com' ? url.pathname.split('/').filter(Boolean).slice(0, 2).join('/') : ''
    return repository || url.hostname || value
  } catch {
    return value
  }
}

/** A 400 from the compose endpoint carries the list of port problems; keep it. */
function asComposeError(error: unknown): unknown {
  if (error instanceof ApiError && error.status === 400) {
    return new ComposeValidationError(error.message, error.status, composeIssues((error as { payload?: unknown }).payload))
  }
  return error
}

function unwrap<T>(result: PromiseSettledResult<T>, label: string, warnings: string[], fallback: T): T {
  if (result.status === 'fulfilled') return result.value
  if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason
  warnings.push(t('{label} is temporarily unavailable.', { label }))
  return fallback
}

export class LiveStoreService {
  async getSnapshot(category = 'All'): Promise<StoreSnapshot> {
    const catalogPath = category && category !== 'All'
      ? `/v2/app_management/apps?category=${encodeURIComponent(category)}`
      : '/v2/app_management/apps'
    const results = await Promise.allSettled([
      apiRequest<ApiEnvelope<CategoryPayload[]>>('/v2/app_management/categories'),
      apiRequest<ApiEnvelope<CatalogPayload>>(catalogPath),
      apiRequest<ApiEnvelope<StoreMetadata[]>>('/v2/app_management/appstore'),
      apiRequest<ApiEnvelope<HardwarePayload>>('/v1/sys/hardware'),
      apiRequest<ApiEnvelope<CatalogPayload>>('/v2/app_management/apps?recommend=true'),
    ] as const)
    const availability = {
      categories: results[0].status === 'fulfilled',
      catalog: results[1].status === 'fulfilled',
      stores: results[2].status === 'fulfilled',
      hardware: results[3].status === 'fulfilled',
    }
    const warnings: string[] = []
    const categoriesPayload = unwrap(results[0], t('Catalog categories'), warnings, { data: [] }).data ?? []
    const catalog = unwrap(results[1], t('The app catalog'), warnings, { data: {} }).data ?? {}
    const stores = unwrap(results[2], t('The list of app sources'), warnings, { data: [] }).data ?? []
    const hardware = unwrap(results[3], t('Host architecture'), warnings, { data: {} }).data ?? {}
    const installed = new Set(catalog.installed ?? [])
    // Recommendations are a nicety: without them the page just has no Recommended row.
    if (results[4].status === 'rejected' && results[4].reason instanceof ApiError && results[4].reason.status === 401) throw results[4].reason
    const recommended = results[4].status === 'fulfilled' ? results[4].value?.data?.list ?? {} : {}
    const sources: StoreSource[] = stores
      .filter((store) => typeof store.url === 'string' && store.url)
      .map((store, index) => ({ id: store.id ?? index, url: store.url as string, label: sourceLabel(store.url as string) }))

    const apps: StoreApplication[] = Object.entries(catalog.list ?? {}).map(([id, app]) => ({
      id: app.store_app_id || id,
      title: localized(app.title) || id,
      tagline: localized(app.tagline) || t('No catalog tagline was provided.'),
      description: localized(app.description) || t('No catalog description was provided.'),
      iconUrl: safeAssetUrl(app.icon), thumbnailUrl: safeAssetUrl(app.thumbnail),
      developer: app.developer || t('Not reported'), author: app.author || t('Not reported'),
      category: app.category || 'AI', architectures: app.architectures ?? [], installed: installed.has(id),
    })).sort((left, right) => Number(right.installed) - Number(left.installed) || left.title.localeCompare(right.title))

    const categories: StoreCategory[] = categoriesPayload.map((category, index) => ({
      id: category.id ?? index, name: category.name || t('Category {index}', { index: index + 1 }),
      description: category.description || '', count: category.count ?? 0,
    }))

    return {
      source: 'registered-catalogs', refreshedAt: new Date().toISOString(), warnings, apps, categories, sources,
      recommendedIds: Object.entries(recommended).map(([id, app]) => app.store_app_id || id),
      registeredStoreCount: stores.length, installedCount: apps.filter((app) => app.installed).length,
      hostArchitecture: hardware.arch || t('Unknown'), availability,
    }
  }

  async validateInstall(appId: string): Promise<InstallValidation> {
    const yaml = await apiRequest<string>(`/v2/app_management/apps/${encodeURIComponent(appId)}/compose`, {
      headers: { Accept: 'application/yaml' },
    })
    if (typeof yaml !== 'string' || !yaml.trim()) throw new Error(t('The registered catalog did not return Compose YAML.'))
    try {
      const response = await apiRequest<{ message?: string }>(
        '/v2/app_management/compose?dry_run=true&check_port_conflict=true',
        { method: 'POST', headers: { 'Content-Type': 'application/yaml' }, body: yaml, timeoutMs: 30_000 },
      )
      return { appId, yaml, message: response.message || t('Compose validation succeeded.') }
    } catch (error) {
      throw asComposeError(error)
    }
  }

  async install(validation: InstallValidation): Promise<string> {
    try {
      const response = await apiRequest<{ message?: string }>(
        '/v2/app_management/compose?check_port_conflict=true',
        { method: 'POST', headers: { 'Content-Type': 'application/yaml' }, body: validation.yaml, timeoutMs: 30_000 },
      )
      return response.message || t('Application installation started.')
    } catch (error) {
      throw asComposeError(error)
    }
  }

  /**
   * Registers an app source. The server only starts the download here and
   * reports later problems in its own log, so success means "accepted".
   */
  async addSource(address: string): Promise<void> {
    let url: URL
    try {
      url = new URL(address.trim())
    } catch {
      throw new ApiError(t('Enter the full address of the app source, starting with https://.'), 400)
    }
    if (url.protocol !== 'https:' && url.protocol !== 'http:') throw new ApiError(t('The address must start with https:// or http://.'), 400)
    await apiRequest(`/v2/app_management/appstore?url=${encodeURIComponent(url.href)}`, { method: 'POST', timeoutMs: 30_000 })
  }

  /** Unregisters the source at this place in the server's list. Read the list again afterwards: the places shift. */
  async removeSource(id: number): Promise<void> {
    await apiRequest(`/v2/app_management/appstore/${encodeURIComponent(String(id))}`, { method: 'DELETE' })
  }
}

export const storeService = new LiveStoreService()
