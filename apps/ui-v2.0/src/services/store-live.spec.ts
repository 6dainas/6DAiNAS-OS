import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number, public payload?: unknown) { super(message) }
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
        '/v2/app_management/apps?recommend=true': { data: { installed: [], list: { ollama: { title: { en_US: 'Ollama' } } } } },
        '/v2/app_management/appstore': { data: [
          { id: 0, url: 'https://example.test/store.zip', store_root: '/private/catalog/root' },
          { id: 1, url: 'https://github.com/example/community-store/archive/refs/heads/main.zip' },
        ] },
        '/v1/sys/hardware': { data: { arch: 'amd64' } },
      }
      return Promise.resolve(responses[path])
    })
  })

  it('normalizes the explicit AI catalog without exposing store filesystem roots', async () => {
    const snapshot = await new LiveStoreService().getSnapshot('AI')

    expect(snapshot.registeredStoreCount).toBe(2)
    expect(snapshot.installedCount).toBe(1)
    expect(snapshot.apps.find((app) => app.id === 'ollama')).toMatchObject({ title: 'Ollama', installed: true })
    expect(snapshot.apps.find((app) => app.id === 'unsafe')?.iconUrl).toBeUndefined()
    expect(JSON.stringify(snapshot)).not.toContain('/private/catalog/root')
  })

  it('loads the whole catalog by default, with its sources and recommendations', async () => {
    const snapshot = await new LiveStoreService().getSnapshot()

    expect(apiRequestMock).toHaveBeenCalledWith('/v2/app_management/apps')
    expect(apiRequestMock).not.toHaveBeenCalledWith('/v2/app_management/apps?category=AI')
    expect(snapshot.recommendedIds).toEqual(['ollama'])
    expect(snapshot.sources).toEqual([
      { id: 0, url: 'https://example.test/store.zip', label: 'example.test' },
      { id: 1, url: 'https://github.com/example/community-store/archive/refs/heads/main.zip', label: 'example/community-store' },
    ])
  })

  it('shows the catalog without a Recommended row when recommendations fail', async () => {
    const answer = apiRequestMock.getMockImplementation()!
    apiRequestMock.mockImplementation((path: string) => path.includes('recommend=true') ? Promise.reject(new Error('down')) : answer(path))

    const snapshot = await new LiveStoreService().getSnapshot()

    expect(snapshot.recommendedIds).toEqual([])
    expect(snapshot.apps).toHaveLength(1)
    expect(snapshot.warnings).toEqual([])
  })

  it('adds a source only from a full web address and removes one by its place in the list', async () => {
    apiRequestMock.mockResolvedValue({ message: 'accepted' })
    const service = new LiveStoreService()

    await expect(service.addSource('not an address')).rejects.toThrow('full address')
    await expect(service.addSource('file:///etc/passwd')).rejects.toThrow('https://')
    expect(apiRequestMock).not.toHaveBeenCalled()

    await service.addSource(' https://example.test/store.zip?a=1 ')
    expect(apiRequestMock).toHaveBeenLastCalledWith(
      '/v2/app_management/appstore?url=https%3A%2F%2Fexample.test%2Fstore.zip%3Fa%3D1',
      expect.objectContaining({ method: 'POST' }),
    )
    await service.removeSource(1)
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v2/app_management/appstore/1', { method: 'DELETE' })
  })

  it('keeps the port problems the server reports when the check fails', async () => {
    const { ApiError } = await import('./http')
    apiRequestMock.mockImplementation((path: string) => {
      if (path.endsWith('/compose')) return Promise.resolve('services:\n  app:\n    image: example/app:1')
      return Promise.reject(new (ApiError as unknown as new (m: string, s: number, p: unknown) => Error)('there are ports in use', 400, { data: { ports_in_use: { TCP: ['8080'] } } }))
    })

    await expect(new LiveStoreService().validateInstall('app')).rejects.toMatchObject({
      name: 'ComposeValidationError', issues: { portsInUse: { tcp: ['8080'], udp: [] }, portsOutOfRange: [] },
    })
  })

  it('preserves per-source unavailability instead of presenting fallback zeros as facts', async () => {
    apiRequestMock.mockRejectedValue(new Error('upstream unavailable'))

    const snapshot = await new LiveStoreService().getSnapshot('All')

    expect(snapshot.availability).toEqual({ categories: false, catalog: false, stores: false, hardware: false })
    expect(snapshot.warnings).toHaveLength(4)
    expect(snapshot.sources).toEqual([])
    expect(snapshot.recommendedIds).toEqual([])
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
