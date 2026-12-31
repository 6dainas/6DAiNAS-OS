import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())
const getAppsSnapshotMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number) { super(message) }
  },
}))

vi.mock('./apps', () => ({ appsService: { getSnapshot: getAppsSnapshotMock } }))

import { LiveAnalyticsService } from './analytics'

describe('LiveAnalyticsService', () => {
  let networkSample = { bytesSent: 1_000, bytesRecv: 2_000, time: 10 }

  beforeEach(() => {
    networkSample = { bytesSent: 1_000, bytesRecv: 2_000, time: 10 }
    apiRequestMock.mockReset()
    apiRequestMock.mockImplementation((path: string) => {
      if (path === '/v1/sys/utilization') return Promise.resolve({
        data: {
          cpu: { percent: [27] }, mem: { usedPercent: 52 },
          net: [{ state: 'up', ...networkSample }], sys_disk: { size: 2_000, used: 800 },
        },
      })
      if (path === '/v1/storage?system=show') return Promise.resolve({
        data: [{ children: [{ size: '1000', used: '450' }] }],
      })
      return Promise.reject(new Error(`Unexpected request: ${path}`))
    })
    getAppsSnapshotMock.mockReset().mockResolvedValue({
      source: 'live', refreshedAt: new Date().toISOString(), warnings: [],
      installedCount: 2, runningCount: 1, updateCount: 0, attentionCount: 0, resourceWatchCount: 1,
      apps: [
        { id: 'light', kind: 'compose', name: 'Light', category: 'Other', status: 'running', cpuPercent: 30, memoryBytes: 100, memoryPercent: 2, updateAvailable: false, canManage: true },
        { id: 'heavy', kind: 'compose', name: 'Heavy', category: 'Other', status: 'running', cpuPercent: 10, memoryBytes: 500, memoryPercent: 5, updateAvailable: false, canManage: true },
      ],
    })
  })

  it('builds a live sample and orders resource-heavy applications', async () => {
    const sample = await new LiveAnalyticsService().getSample()

    expect(sample.source).toBe('live-session')
    expect(sample.availability).toEqual({ system: true, storage: true, applications: true })
    expect(sample.point).toMatchObject({ cpuPercent: 27, memoryPercent: 52, storagePercent: 45 })
    expect(sample.installedApps).toBe(2)
    expect(sample.runningApps).toBe(1)
    expect(sample.topApps.map((app) => app.id)).toEqual(['heavy', 'light'])
  })

  it('works out used storage from size and free space when "used" is empty', async () => {
    const answer = apiRequestMock.getMockImplementation()!
    apiRequestMock.mockImplementation((path: string) => path === '/v1/storage?system=show'
      ? Promise.resolve({ data: [{ children: [{ size: '1000', used: '', avail: '940' }] }] })
      : answer(path))

    const sample = await new LiveAnalyticsService().getSample()

    expect(sample.point.storagePercent).toBe(6)
  })

  it('calculates network rates from consecutive backend counters', async () => {
    const service = new LiveAnalyticsService()
    await service.getSample()
    networkSample = { bytesSent: 1_600, bytesRecv: 3_200, time: 20 }

    const sample = await service.getSample()

    expect(sample.point.networkSentPerSecond).toBe(60)
    expect(sample.point.networkReceivedPerSecond).toBe(120)
  })

  it('records source availability so failed requests are never presented as measured zeros', async () => {
    apiRequestMock.mockRejectedValue(new Error('gateway offline'))
    getAppsSnapshotMock.mockRejectedValue(new Error('gateway offline'))

    const sample = await new LiveAnalyticsService().getSample()

    expect(sample.availability).toEqual({ system: false, storage: false, applications: false })
    expect(sample.point.availability).toEqual(sample.availability)
    expect(sample.topApps).toEqual([])
    expect(sample.warnings).toEqual(expect.arrayContaining([
      'System metrics is temporarily unavailable.',
      'Storage metrics is temporarily unavailable.',
      'Application metrics is temporarily unavailable.',
    ]))
  })
})
