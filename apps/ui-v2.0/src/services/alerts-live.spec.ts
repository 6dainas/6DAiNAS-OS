import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number) { super(message) }
  },
}))

import { LiveAlertsService } from './alerts'

describe('LiveAlertsService', () => {
  beforeEach(() => {
    apiRequestMock.mockReset()
    apiRequestMock.mockImplementation((path: string) => {
      const responses: Record<string, unknown> = {
        '/v2/users/events': [{
          uuid: 'stored-one', source_id: 'app-management', name: 'app:restart-error', timestamp: 1_786_500_000_000,
          properties: '{"app:name":"Media Vault","message":"Restart failed"}',
        }],
        '/v1/sys/utilization': {
          data: { cpu: { temperature: 82 }, mem: { usedPercent: 72 }, sys_disk: { health: true } },
        },
        '/v1/storage?system=show': { data: [{ children: [{ size: '1000', used: '850' }] }] },
        '/v1/disks/health': { data: [{ id: 'disk-health:WD1', severity: 'critical', title: 'Disk is failing: WDC (/dev/sdb)', message: 'Replace it.', since: '2027-01-01T04:00:00Z' }] },
        '/v2/app_management/web/appgrid': {
          data: [{ name: 'worker', title: { en_us: 'Worker' }, status: 'restarting' }],
        },
        '/v2/app_management/apps/upgradable': {
          data: [{ store_app_id: 'media', title: '{"en_US":"Media Vault"}', version: '2.0.0' }],
        },
      }
      return Promise.resolve(responses[path])
    })
  })

  it('combines stored events with honest current-state alerts', async () => {
    const snapshot = await new LiveAlertsService().getSnapshot()

    expect(snapshot.storedEventCount).toBe(1)
    expect(snapshot.countsComplete).toBe(true)
    expect(snapshot.alerts).toEqual(expect.arrayContaining([
      expect.objectContaining({ id: 'stored-one', severity: 'critical', source: 'stored-event', dismissible: true }),
      expect.objectContaining({ id: 'current-cpu-temperature', severity: 'warning', source: 'derived-current', dismissible: false }),
      expect.objectContaining({ id: 'current-storage-capacity', category: 'storage' }),
      expect.objectContaining({ id: 'disk-health:WD1', severity: 'critical', category: 'storage', message: 'Replace it.', timestamp: '2027-01-01T04:00:00.000Z', dismissible: false }),
      expect.objectContaining({ id: 'current-app-worker', category: 'applications' }),
      expect.objectContaining({ id: 'current-update-media', severity: 'info' }),
    ]))
  })

  it('uses the severity and title a service states in the shared alert format', async () => {
    apiRequestMock.mockImplementation((path: string) => Promise.resolve(path === '/v2/users/events'
      ? [{ uuid: 'backup', source_id: 'casaos', name: 'casaos:config_backup', properties: '{"severity":"critical","title":"Backup failed","message":"Disk full"}' }]
      : { data: [] }))
    const snapshot = await new LiveAlertsService().getSnapshot()
    expect(snapshot.alerts).toEqual([expect.objectContaining({ severity: 'critical', title: 'Backup failed', message: 'Disk full' })])
  })

  it('marks alert counts incomplete when any source fails instead of claiming the system is clear', async () => {
    apiRequestMock.mockRejectedValue(new Error('gateway offline'))

    const snapshot = await new LiveAlertsService().getSnapshot()

    expect(snapshot.countsComplete).toBe(false)
    expect(Object.values(snapshot.availability).every((available) => !available)).toBe(true)
    expect(snapshot.alerts).toEqual([])
    expect(snapshot.warnings).toHaveLength(6)
  })

  it('deletes only stored events using the encoded event endpoint', async () => {
    apiRequestMock.mockResolvedValue({})
    await new LiveAlertsService().dismiss('event/id')
    expect(apiRequestMock).toHaveBeenCalledWith('/v2/users/event/event%2Fid', { method: 'DELETE' })
  })
})
