import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number) { super(message) }
  },
}))

import { LiveNetworkService } from './network'

describe('LiveNetworkService', () => {
  let counter = { bytesSent: 1_000, bytesRecv: 2_000, time: 10 }

  beforeEach(() => {
    counter = { bytesSent: 1_000, bytesRecv: 2_000, time: 10 }
    apiRequestMock.mockReset()
    apiRequestMock.mockImplementation((path: string) => {
      const responses: Record<string, unknown> = {
        '/v1/sys/utilization': { data: { net: [{ name: 'eth0', state: 'up', packetsSent: 20, packetsRecv: 30, errin: 1, dropin: 2, ...counter }] } },
        '/v1/gateway/port': { data: '80' },
        '/v2/app_management/web/appgrid': { data: [{ name: 'media', title: { en_us: 'Media Vault' }, status: 'running', port: '8096', scheme: 'http' }] },
      }
      return Promise.resolve(responses[path])
    })
  })

  it('normalizes live adapters and declared service ports', async () => {
    const snapshot = await new LiveNetworkService().getSnapshot()

    expect(snapshot.activeAdapterCount).toBe(1)
    expect(snapshot.adapters[0]).toMatchObject({ name: 'eth0', errors: 1, drops: 2 })
    expect(snapshot.publishedServices).toEqual(expect.arrayContaining([
      expect.objectContaining({ name: '6DAiNAS-OS Gateway', port: 80, source: 'gateway' }),
      expect.objectContaining({ name: 'Media Vault', port: 8096, source: 'application' }),
    ]))
  })

  it('derives rates only from consecutive backend counter timestamps', async () => {
    const service = new LiveNetworkService()
    await service.getSnapshot()
    counter = { bytesSent: 1_500, bytesRecv: 3_000, time: 20 }

    const snapshot = await service.getSnapshot()

    expect(snapshot.totalSentPerSecond).toBe(50)
    expect(snapshot.totalReceivedPerSecond).toBe(100)
  })

  it('rejects invalid declared ports', async () => {
    apiRequestMock.mockImplementation((path: string) => Promise.resolve(path === '/v2/app_management/web/appgrid'
      ? { data: [{ name: 'bad', port: '70000' }, { name: 'text', port: 'not-a-port' }] }
      : path === '/v1/gateway/port' ? { data: '0' } : { data: { net: [] } }))

    const snapshot = await new LiveNetworkService().getSnapshot()

    expect(snapshot.publishedServices).toEqual([])
  })

  it('preserves counter and service-source unavailability', async () => {
    apiRequestMock.mockRejectedValue(new Error('upstream unavailable'))

    const snapshot = await new LiveNetworkService().getSnapshot()

    expect(snapshot.availability).toEqual({ counters: false, gateway: false, applications: false })
    expect(snapshot.warnings).toHaveLength(3)
  })
})
