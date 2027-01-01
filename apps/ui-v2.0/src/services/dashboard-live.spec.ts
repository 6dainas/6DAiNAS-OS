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
        '/v1/sys/version/current': '0.6.0',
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
    // That one asks GitHub, and the dashboard would wait for it (15 s without internet).
    expect(apiRequestMock).not.toHaveBeenCalledWith('/v1/sys/version')
    expect(snapshot.notificationCount).toBe(1)
    expect(snapshot.metrics.find((metric) => metric.id === 'cpu')?.value).toBe('25%')
    expect(snapshot.metrics.every((metric) => metric.available)).toBe(true)
    expect(snapshot.storage.percent).toBe(40)
    expect(snapshot.favoriteApps[0]).toMatchObject({ name: 'Media', status: 'running' })
    expect(snapshot.favoriteApps[0]?.url).toContain(':8096/')
    expect(snapshot.warnings).toEqual([])
    expect(snapshot.metrics.map((metric) => metric.label)).toEqual(['CPU', 'Memory', 'Storage', 'Network'])
    expect(snapshot.health.checks.map((check) => [check.name, check.value, check.healthy])).toEqual([
      ['Apps', '1 of 1 running', true], ['CPU temperature', '61 °C', true], ['Memory', '50% used', true], ['Storage', '40% used', true],
    ])
  })

  it('works out used space from size and free space when storage leaves "used" empty', async () => {
    const answer = apiRequestMock.getMockImplementation()!
    apiRequestMock.mockImplementation((path: string) => path === '/v1/storage?system=show'
      ? Promise.resolve({ success: 200, data: [{
        disk_name: 'System', path: '/dev/sdd', type: 'disk',
        children: [{ size: '10000', used: '', avail: '7500' }],
      }] })
      : answer(path))

    const snapshot = await new LiveDashboardService().getSnapshot()

    expect(snapshot.storage.percent).toBe(25)
    expect(snapshot.storage.disks[0]).toMatchObject({ used: '25%' })
  })

  it('does not call a board without a temperature sensor cold, or unhealthy', async () => {
    const answer = apiRequestMock.getMockImplementation()!
    apiRequestMock.mockImplementation((path: string) => path === '/v1/sys/utilization'
      ? Promise.resolve({ success: 200, data: { cpu: { percent: 25, num: 4, temperature: 0 }, mem: { total: 16_000, used: 8_000, usedPercent: 50 } } })
      : answer(path))

    const snapshot = await new LiveDashboardService().getSnapshot()

    expect(snapshot.metrics[0].detail).toBe('4 cores')
    expect(snapshot.health.checks[1]).toMatchObject({ name: 'CPU temperature', value: 'No sensor', available: false })
    expect(snapshot.health).toMatchObject({ status: 'Good', score: 100, complete: true })
  })

  it('marks every failed data source unavailable instead of reporting healthy zero values', async () => {
    apiRequestMock.mockRejectedValue(new Error('gateway offline'))

    const snapshot = await new LiveDashboardService().getSnapshot()

    expect(snapshot.metrics.map((metric) => metric.value)).toEqual(['—', '—', '—', '—'])
    expect(snapshot.metrics.every((metric) => !metric.available)).toBe(true)
    expect(snapshot.health).toMatchObject({ status: 'Unavailable', score: null, complete: false })
    expect(snapshot.storage.available).toBe(false)
    expect(snapshot.favoriteAppsAvailable).toBe(false)
    expect(snapshot.insights.map((insight) => insight.title)).toEqual([
      'Storage insight unavailable', 'Application insight unavailable',
    ])
  })
})
