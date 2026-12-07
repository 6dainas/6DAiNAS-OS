import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number) {
      super(message)
    }
  },
}))

import { ApiError } from './http'
import { ComposeValidationError, LiveAppsService, MAX_COMPOSE_BYTES } from './apps'

describe('LiveAppsService', () => {
  beforeEach(() => {
    apiRequestMock.mockReset()
    apiRequestMock.mockImplementation((path: string) => {
      const responses: Record<string, unknown> = {
        '/v2/app_management/web/appgrid': {
          data: [
            {
              app_type: 'v2app', author_type: 'official', name: 'media',
              title: { en_US: 'Media Vault' }, status: 'running', port: '8097', scheme: 'http',
            },
            {
              app_type: 'container', name: 'container-id',
              title: { en_us: 'Legacy Worker' }, status: 'exited',
            },
          ],
        },
        '/v1/container/usage': {
          success: 200,
          data: [{
            title: 'media-main',
            data: {
              name: '/media-main',
              cpu_stats: { cpu_usage: { total_usage: 200 }, system_cpu_usage: 1000, online_cpus: 4 },
              memory_stats: { usage: 512, limit: 2048 },
            },
            previous: {
              cpu_stats: { cpu_usage: { total_usage: 100 }, system_cpu_usage: 500 },
            },
          }],
        },
        '/v2/app_management/apps/upgradable': {
          data: [{ store_app_id: 'media', title: '{"en_US":"Media Vault"}', version: '2.0.0' }],
        },
      }
      return Promise.resolve(responses[path])
    })
  })

  it('joins app identity, usage and update contracts into safe UI models', async () => {
    const snapshot = await new LiveAppsService().getSnapshot()

    expect(snapshot.installedCount).toBe(2)
    expect(snapshot.runningCount).toBe(1)
    expect(snapshot.updateCount).toBe(1)
    expect(snapshot.apps[0]).toMatchObject({
      id: 'container-id', name: 'Legacy Worker', kind: 'container', canManage: false,
    })
    expect(snapshot.apps[1]).toMatchObject({
      id: 'media', name: 'Media Vault', kind: 'compose', canManage: true,
      memoryBytes: 512, memoryPercent: 25, cpuPercent: 80, updateAvailable: true,
    })
    expect(snapshot.apps[1]?.launchUrl).toContain(':8097/')
  })

  it('sends the lifecycle status as the OpenAPI string request body', async () => {
    apiRequestMock.mockResolvedValue({ message: 'accepted' })

    await new LiveAppsService().setLifecycle('media vault', 'restart')

    expect(apiRequestMock).toHaveBeenCalledWith(
      '/v2/app_management/compose/media%20vault/status',
      { method: 'PUT', body: '"restart"' },
    )
  })

  it('validates compose YAML with a dry run and a port-conflict check', async () => {
    apiRequestMock.mockResolvedValue({ message: 'only validation has been done' })
    const yaml = 'name: web\nservices:\n  web:\n    image: nginx\n'

    await expect(new LiveAppsService().validateCompose(yaml)).resolves.toBe('only validation has been done')

    expect(apiRequestMock).toHaveBeenCalledWith(
      '/v2/app_management/compose?dry_run=true&check_port_conflict=true',
      expect.objectContaining({ method: 'POST', body: yaml, headers: { 'Content-Type': 'application/yaml' } }),
    )
  })

  it('installs compose YAML without dry run', async () => {
    apiRequestMock.mockResolvedValue({ message: 'installing' })

    await new LiveAppsService().installCompose('services:\n  web:\n    image: nginx\n')

    expect(apiRequestMock.mock.calls[0]?.[0]).toBe('/v2/app_management/compose?dry_run=false&check_port_conflict=true')
  })

  it('decodes ComposeAppValidationErrors from a 400 response', async () => {
    const error = Object.assign(new ApiError('there are ports in use', 400), {
      payload: { message: 'there are ports in use', data: { ports_in_use: { TCP: ['8080'], UDP: [53] } } },
    })
    apiRequestMock.mockRejectedValue(error)

    const result = await new LiveAppsService().validateCompose('services: {}').catch((reason: unknown) => reason)

    expect(result).toBeInstanceOf(ComposeValidationError)
    expect((result as ComposeValidationError).issues).toEqual({
      portsInUse: { tcp: ['8080'], udp: ['53'] },
      portsOutOfRange: [],
    })
  })

  it('refuses empty or oversized compose files before calling the API', async () => {
    await expect(new LiveAppsService().validateCompose('   ')).rejects.toThrow('Paste or upload')
    await expect(new LiveAppsService().installCompose('x'.repeat(MAX_COMPOSE_BYTES + 1))).rejects.toThrow('larger than')
    expect(apiRequestMock).not.toHaveBeenCalled()
  })
})
