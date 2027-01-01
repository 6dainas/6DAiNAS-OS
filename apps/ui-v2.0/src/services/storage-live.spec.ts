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
import { LiveStorageService, parseDiskList, parseMerges, parseStorageList } from './storage'
import type { StorageVolume } from '@/types/storage'

const storageList = {
  success: 200,
  message: 'ok',
  data: [
    {
      disk_name: 'System', path: '/dev/nvme0n1', size: 512_000_000_000, type: 'nvme',
      children: [{
        uuid: 'sys-uuid', mount_point: '/', size: '500000000000', avail: '400000000000', used: '100000000000',
        type: 'ext4', path: '/dev/nvme0n1p2', drive_name: 'nvme0n1p2', label: 'System', persisted_in: 'none',
      }],
    },
    {
      disk_name: 'WDC WD40EFRX', path: '/dev/sdb', size: 4_000_000_000_000, type: 'sata',
      children: [
        {
          uuid: 'media-uuid', mount_point: '/media/Storage1', size: '4000000000000', avail: '1000000000000', used: '3000000000000',
          type: 'ext4', path: '/dev/sdb1', drive_name: 'sdb1', label: 'Storage1', persisted_in: 'casaos',
        },
        { uuid: 'broken', size: 'not-a-number' },
      ],
    },
  ],
}

const diskList = {
  success: 200,
  message: 'ok',
  data: {
    disks: [
      { name: 'nvme0n1', path: '/dev/nvme0n1', model: 'System', size: 512_000_000_000, disk_type: 'SSD', health: 'true', temperature: 41, children_number: 2 },
      { name: 'sdb', path: '/dev/sdb', model: 'WDC WD40EFRX', size: 4_000_000_000_000, disk_type: 'HDD', health: 'false', temperature: 0, children_number: 1 },
      { name: 'sdc', path: '/dev/sdc', model: 'Samsung T7', size: 1_000_000_000_000, disk_type: 'USB', health: 'true', temperature: 35, serial: 'S1', health_checked_at: '2027-01-01T04:00:00Z', health_problem: { severity: 'warning', message: 'Sectors waiting to be replaced: 8.' } },
      { model: 'no path' },
    ],
    avail: [{ name: 'sdc', path: '/dev/sdc', model: 'Samsung T7', size: 1_000_000_000_000, disk_type: 'USB', health: 'true', temperature: 35, serial: 'S1' }],
  },
}

function respond(overrides: Record<string, unknown> = {}) {
  apiRequestMock.mockImplementation((path: string) => {
    const responses: Record<string, unknown> = {
      '/v1/storage?system=show': storageList,
      '/v1/disks': diskList,
      '/v1/disks/pools': { success: 200, data: [{ id: 'pool-health:mdadm:md0', name: 'md0', kind: 'mdadm', level: 'raid5', state: 'rebuilding', progress: 25, disks_total: 3, disks_working: 2, message: 'Copying.' }, { id: 'x', state: 'new-state' }] },
      '/v2/local_storage/merge?mount_point=%2FDATA': { message: 'ok', data: [{ mount_point: '/DATA', fstype: 'fuse.mergerfs', source_volume_uuids: ['gone-uuid'] }] },
      ...overrides,
    }
    const value = responses[path]
    return value instanceof Error ? Promise.reject(value) : Promise.resolve(value)
  })
}

const volume: StorageVolume = {
  id: 'media-uuid', uuid: 'media-uuid', name: 'Storage1', fsType: 'ext4', path: '/dev/sdb1', mountPoint: '/media/Storage1',
  diskPath: '/dev/sdb', diskModel: 'WDC WD40EFRX', deviceName: 'sdb1', isSystem: false, persistedIn: 'casaos', merged: false,
  size: 4e12, used: 3e12, available: 1e12, percent: 75,
}

describe('LiveStorageService', () => {
  beforeEach(() => {
    apiRequestMock.mockReset()
    respond()
  })

  it('validates and joins storage, drive and merge contracts', async () => {
    const snapshot = await new LiveStorageService().getSnapshot()

    expect(snapshot.storageAvailable).toBe(true)
    expect(snapshot.drivesAvailable).toBe(true)
    expect(snapshot.raidPools).toEqual([{ id: 'pool-health:mdadm:md0', name: 'md0', kind: 'mdadm · raid5', state: 'rebuilding', progress: 25, disksTotal: 3, disksWorking: 2, message: 'Copying.' }])
    expect(snapshot.volumes.map((item) => item.name)).toEqual(['System', 'Storage1'])
    expect(snapshot.volumes[0]).toMatchObject({ isSystem: true, fsType: 'ext4', mountPoint: '/' })
    expect(snapshot.volumes[1]).toMatchObject({
      diskModel: 'WDC WD40EFRX', diskPath: '/dev/sdb', size: 4e12, used: 3e12, available: 1e12, percent: 75, merged: false,
    })
    expect(snapshot.drives.map((drive) => drive.name)).toEqual(['nvme0n1', 'sdb', 'sdc'])
    expect(snapshot.drives[0]).toMatchObject({ isSystem: true, interface: 'NVME', healthy: true, temperatureC: 41 })
    expect(snapshot.drives.find((drive) => drive.serial === 'S1')).toMatchObject({ healthy: true, healthCheckedAt: '2027-01-01T04:00:00Z', healthProblem: { severity: 'warning', message: 'Sectors waiting to be replaced: 8.' } })
    expect(snapshot.drives[1]).toMatchObject({ interface: 'SATA', diskType: 'HDD', healthy: false, temperatureC: undefined, unused: false })
    expect(snapshot.unusedDrives).toHaveLength(1)
    expect(snapshot.unusedDrives[0]).toMatchObject({ name: 'sdc', unused: true, interface: 'USB' })
    expect(snapshot.merge).toMatchObject({ enabled: true, sourceUuids: ['gone-uuid'], missingUuids: ['gone-uuid'] })
    expect(snapshot.totals).toMatchObject({ size: 4.5e12, used: 3.1e12 })
    expect(snapshot.warnings.join(' ')).toContain('2 incomplete storage entries were ignored')
    expect(snapshot.warnings.join(' ')).toContain('1 merged storage is missing')
  })

  it('rejects malformed envelopes instead of rendering them', () => {
    expect(() => parseStorageList({ success: 200, data: { not: 'an array' } })).toThrow('unexpected storage list')
    expect(() => parseStorageList({ success: 500, message: 'lsblk failed', data: [] })).toThrow('lsblk failed')
    expect(() => parseDiskList({ success: 200, data: [] })).toThrow('unexpected drive list')
    expect(() => parseMerges('nope')).toThrow('unexpected merge')
  })

  it('reports a partial snapshot when one source fails', async () => {
    respond({ '/v1/disks': new ApiError('Bad gateway', 502) })
    const snapshot = await new LiveStorageService().getSnapshot()

    expect(snapshot.storageAvailable).toBe(true)
    expect(snapshot.drivesAvailable).toBe(false)
    expect(snapshot.drives).toEqual([])
    expect(snapshot.warnings.join(' ')).toContain('Drive inventory is temporarily unavailable')
  })

  it('fails when no storage source responds and keeps 401 for re-authentication', async () => {
    respond({ '/v1/disks': new ApiError('Bad gateway', 502), '/v1/storage?system=show': new ApiError('Down', 503) })
    await expect(new LiveStorageService().getSnapshot()).rejects.toThrow('Down')

    respond({ '/v1/disks': new ApiError('Unauthorized', 401) })
    await expect(new LiveStorageService().getSnapshot()).rejects.toMatchObject({ status: 401 })
  })

  it('disables merging when mergerfs is not installed', async () => {
    respond({
      '/v2/local_storage/merge?mount_point=%2FDATA': new ApiError('mergerfs is not enabled', 503),
      '/v2/local_storage/merge/init': new ApiError('mergerfs is not installed', 503),
    })
    const snapshot = await new LiveStorageService().getSnapshot()

    expect(snapshot.merge.enabled).toBe(false)
    expect(snapshot.merge.unavailableReason).toContain('mergerfs is not installed')
  })

  it('offers merging when mergerfs is installed and there is no pool yet', async () => {
    respond({
      '/v2/local_storage/merge?mount_point=%2FDATA': new ApiError('mergerfs is not enabled', 503),
      '/v2/local_storage/merge/init': { data: 'uninitialized' },
    })
    const snapshot = await new LiveStorageService().getSnapshot()

    expect(snapshot.merge).toMatchObject({ enabled: true, sourceUuids: [], missingUuids: [] })
  })

  it('sends the release request bodies for create, format and remove', async () => {
    apiRequestMock.mockReset()
    apiRequestMock.mockResolvedValue({ success: 200, message: 'ok' })
    const service = new LiveStorageService()

    await service.createStorage({ drivePath: '/dev/sdc', name: 'Storage2', format: true })
    await service.formatStorage(volume)
    await service.removeStorage(volume)

    expect(apiRequestMock).toHaveBeenNthCalledWith(1, '/v1/storage', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ path: '/dev/sdc', name: 'Storage2', format: true }),
    }))
    expect(apiRequestMock).toHaveBeenNthCalledWith(2, '/v1/storage', expect.objectContaining({
      method: 'PUT', body: JSON.stringify({ path: '/dev/sdb1', volume: '/media/Storage1' }),
    }))
    expect(apiRequestMock).toHaveBeenNthCalledWith(3, '/v1/disks', expect.objectContaining({
      method: 'DELETE', body: JSON.stringify({ path: '/dev/sdb' }),
    }))
  })

  it('surfaces failures reported inside an HTTP 200 envelope and guards invalid input', async () => {
    apiRequestMock.mockReset()
    apiRequestMock.mockResolvedValue({ success: 500, message: '/dev/sdc1\n' })
    const service = new LiveStorageService()

    await expect(service.createStorage({ drivePath: '/dev/sdc', name: 'Storage2', format: false })).rejects.toThrow('Some partitions could not be mounted: /dev/sdc1')
    await expect(service.createStorage({ drivePath: '/dev/sdc', name: '../etc', format: false })).rejects.toThrow('storage name')
    await expect(service.formatStorage({ ...volume, isSystem: true })).rejects.toThrow('OS storage')
    await expect(service.removeStorage({ ...volume, merged: true })).rejects.toThrow('merge')
  })

  it('ejects the whole drive, and says why it could not as a sentence', async () => {
    const drive = { path: '/dev/sdz' } as Parameters<LiveStorageService['ejectDrive']>[0]
    apiRequestMock.mockReset()
    apiRequestMock.mockResolvedValueOnce({ success: 200 })
    await new LiveStorageService().ejectDrive(drive)
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/disks/usb', expect.objectContaining({ method: 'DELETE', body: JSON.stringify({ path: '/dev/sdz' }) }))

    apiRequestMock.mockRejectedValueOnce(new Error('the drive is in use'))
    await expect(new LiveStorageService().ejectDrive(drive)).rejects.toThrow('The drive is in use.')
  })

  it('initialises mergerfs before setting the merge sources', async () => {
    apiRequestMock.mockReset()
    apiRequestMock.mockImplementation((path: string, options?: RequestInit) => {
      if (path === '/v2/local_storage/merge/init' && !options) return Promise.resolve({ data: 'uninitialized' })
      return Promise.resolve({ message: 'ok' })
    })

    await new LiveStorageService().mergeStorages(['media-uuid', 'media-uuid', ' '])

    expect(apiRequestMock).toHaveBeenNthCalledWith(2, '/v2/local_storage/merge/init', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ mount_point: '/DATA' }),
    }))
    expect(apiRequestMock).toHaveBeenNthCalledWith(3, '/v2/local_storage/merge', expect.objectContaining({
      method: 'POST', body: JSON.stringify({ fstype: 'fuse.mergerfs', mount_point: '/DATA', source_volume_uuids: ['media-uuid'] }),
    }))
  })
})
