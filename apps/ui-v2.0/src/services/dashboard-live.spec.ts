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

import { LiveDashboardService } from './dashboard'

describe('LiveDashboardService', () => {
  beforeEach(() => {
    apiRequestMock.mockReset()
    apiRequestMock.mockImplementation((path: string) => {
      const responses: Record<string, unknown> = {
        '/v1/users/current': { success: 200, data: { username: 'live-admin' } },
        '/v1/sys/utilization': {
          success: 200,
          data: {
            cpu: { percent: 25, num: 4, temperature: 61 },
            mem: { total: 16_000, used: 8_000, usedPercent: 50 },
            net: [{ name: 'eth0', state: 'up', bytesSent: 1000, bytesRecv: 2000, time: 10 }],
            sys_disk: { size: 10_000, used: 4_000, health: true },
          },
        },
        '/v1/storage?system=show': {
          success: 200,
          data: [{
            disk_name: 'System', path: '/dev/sda', type: 'ssd',
            children: [{ size: '10000', used: '4000', avail: '6000' }],
          }],
        },
        '/v2/app_management/web/appgrid': {
          data: [{
            name: 'media', title: { en_us: 'Media' }, status: 'running',
            port: '8096', scheme: 'http', icon: 'https://example.test/media.png',
          }],
        },
        '/v1/sys/version': { success: 200, data: { current_version: '0.6.0' } },
        '/v2/users/events': [{ event_uuid: 'one' }],
      }
      return Promise.resolve(responses[path])
    })
  })

  it('normalizes live gateway responses without fixture values', async () => {
    const snapshot = await new LiveDashboardService().getSnapshot()

    expect(snapshot.source).toBe('live')
    expect(snapshot.userName).toBe('live-admin')
    expect(snapshot.version).toBe('0.6.0')
    expect(snapshot.notificationCount).toBe(1)
    expect(snapshot.metrics.find((metric) => metric.id === 'cpu')?.value).toBe('25%')
    expect(snapshot.metrics.every((metric) => metric.available)).toBe(true)
    expect(snapshot.storage.percent).toBe(40)
    expect(snapshot.favoriteApps[0]).toMatchObject({ name: 'Media', status: 'running' })
    expect(snapshot.favoriteApps[0]?.url).toContain(':8096/')
    expect(snapshot.warnings).toEqual([])
  })

  it('marks every failed data source unavailable instead of reporting healthy zero values', async () => {
    apiRequestMock.mockRejectedValue(new Error('gateway offline'))

    const snapshot = await new LiveDashboardService().getSnapshot()

    expect(snapshot.metrics.map((metric) => metric.value)).toEqual(['—', '—', '—', '—', '—'])
    expect(snapshot.metrics.every((metric) => !metric.available)).toBe(true)
    expect(snapshot.health).toMatchObject({ status: 'Unavailable', score: null, complete: false })
    expect(snapshot.storage.available).toBe(false)
    expect(snapshot.favoriteAppsAvailable).toBe(false)
    expect(snapshot.insights.map((insight) => insight.title)).toEqual([
      'Storage insight unavailable', 'Application insight unavailable',
    ])
  })
})
