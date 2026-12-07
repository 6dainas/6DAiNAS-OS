import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number) { super(message) }
  },
}))

import { LiveStoreService } from './store'

describe('LiveStoreService', () => {
  beforeEach(() => {
    apiRequestMock.mockReset()
    apiRequestMock.mockImplementation((path: string) => {
      const responses: Record<string, unknown> = {
        '/v2/app_management/categories': { data: [{ id: 1, name: 'AI', description: 'AI Apps', count: 2 }] },
        '/v2/app_management/apps?category=AI': { data: { installed: ['ollama'], list: {
          ollama: { title: { en_US: 'Ollama' }, tagline: { en_US: 'Local models' }, description: { en_US: 'Run models locally.' }, icon: 'https://cdn.example.test/ollama.svg', developer: 'Ollama', author: 'Catalog', category: 'AI', architectures: ['amd64'] },
          unsafe: { title: { en_US: 'Unsafe Icon' }, icon: 'http://insecure.example.test/icon.png', category: 'AI' },
        } } },
        '/v2/app_management/apps': { data: { installed: ['ollama'], list: {
          ollama: { title: { en_US: 'Ollama' }, tagline: { en_US: 'Local models' }, description: { en_US: 'Run models locally.' }, developer: 'Ollama', category: 'AI', architectures: ['amd64'] },
        } } },
        '/v2/app_management/appstore': { data: [{ id: 0, url: 'https://example.test/store.zip', store_root: '/private/catalog/root' }] },
        '/v1/sys/hardware': { data: { arch: 'amd64' } },
      }
      return Promise.resolve(responses[path])
    })
  })

  it('normalizes the explicit AI catalog without exposing store filesystem roots', async () => {
    const snapshot = await new LiveStoreService().getSnapshot()

    expect(snapshot.registeredStoreCount).toBe(1)
    expect(snapshot.installedCount).toBe(1)
    expect(snapshot.apps.find((app) => app.id === 'ollama')).toMatchObject({ title: 'Ollama', installed: true })
    expect(snapshot.apps.find((app) => app.id === 'unsafe')?.iconUrl).toBeUndefined()
    expect(JSON.stringify(snapshot)).not.toContain('/private/catalog/root')
  })

  it('uses the unfiltered catalog endpoint for the full marketplace', async () => {
    await new LiveStoreService().getSnapshot('All')

    expect(apiRequestMock).toHaveBeenCalledWith('/v2/app_management/apps')
    expect(apiRequestMock).not.toHaveBeenCalledWith('/v2/app_management/apps?category=AI')
  })

  it('preserves per-source unavailability instead of presenting fallback zeros as facts', async () => {
    apiRequestMock.mockRejectedValue(new Error('upstream unavailable'))

    const snapshot = await new LiveStoreService().getSnapshot('All')

    expect(snapshot.availability).toEqual({ categories: false, catalog: false, stores: false, hardware: false })
    expect(snapshot.warnings).toHaveLength(4)
  })

  it('performs a dry run before returning an install validation', async () => {
    apiRequestMock.mockImplementation((path: string) => {
      if (path.endsWith('/compose')) return Promise.resolve('services:\n  app:\n    image: example/app:1')
      if (path.includes('dry_run=true')) return Promise.resolve({ message: 'validation passed' })
      return Promise.reject(new Error(`Unexpected request: ${path}`))
    })

    const validation = await new LiveStoreService().validateInstall('app/id')

    expect(validation).toMatchObject({ appId: 'app/id', message: 'validation passed' })
    expect(apiRequestMock).toHaveBeenCalledWith('/v2/app_management/apps/app%2Fid/compose', {
      headers: { Accept: 'application/yaml' },
    })
    expect(apiRequestMock).toHaveBeenCalledWith('/v2/app_management/compose?dry_run=true&check_port_conflict=true', expect.objectContaining({
      method: 'POST', body: validation.yaml,
    }))
  })

  it('installs only a previously supplied validated YAML document', async () => {
    apiRequestMock.mockResolvedValue({ message: 'installation started' })
    const validation = { appId: 'ollama', yaml: 'services:\n  ollama:\n    image: ollama/ollama:1', message: 'passed' }

    const message = await new LiveStoreService().install(validation)

    expect(message).toBe('installation started')
    expect(apiRequestMock).toHaveBeenCalledWith('/v2/app_management/compose?check_port_conflict=true', expect.objectContaining({
      method: 'POST', body: validation.yaml,
    }))
  })
})
