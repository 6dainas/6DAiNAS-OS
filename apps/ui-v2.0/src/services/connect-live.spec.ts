import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number, public payload?: unknown) { super(message) }
  },
}))

import { ApiError } from './http'
import { connectionHost, LiveConnectService } from './connect'

describe('LiveConnectService', () => {
  beforeEach(() => {
    apiRequestMock.mockReset()
    apiRequestMock.mockImplementation((path: string) => {
      const responses: Record<string, unknown> = {
        '/v1/users/current': { data: { username: 'admin' } },
        '/v1/file/peers': { data: [{
          id: 'peer-1', display_name: 'Studio Laptop', device_name: 'laptop', model: 'Notebook',
          ip: '10.0.0.12', os: 'Linux', browser: 'Firefox', online: true, Updated: 1_786_500_000,
        }] },
        '/v1/samba/connections': { data: [{
          id: 4, host: 'files.example.lan', port: 445, username: 'media',
          password: 'do-not-expose', mount_point: '/mnt/private/remote', shares: ['Media'],
        }] },
        '/v1/samba/shares': { data: [{ id: 7, path: '/home/admin/private/Photos', anonymous: true }] },
        '/v1/sys/utilization': { data: { net: [{ name: 'eth0', state: 'up', bytesSent: 120, bytesRecv: 240 }] } },
        '/v2/users/events': [{ uuid: 'disk-1', source_id: 'local-storage', name: 'local-storage:disk:added', properties: '{}' }],
      }
      if (path === '/v1/samba/shares/status') {
        return Promise.reject(new ApiError('Service is not running', 500, { message: 'Service is not running' }))
      }
      return Promise.resolve(responses[path])
    })
  })

  it('builds connection observations while excluding credentials and absolute paths', async () => {
    const snapshot = await new LiveConnectService().getSnapshot()

    expect(snapshot.userName).toBe('admin')
    expect(snapshot.onlinePeerCount).toBe(1)
    expect(snapshot.sambaRunning).toBe(false)
    expect(snapshot.interfaces).toEqual([{ id: 'eth0', name: 'eth0', state: 'up', bytesSent: 120, bytesReceived: 240 }])
    expect(snapshot.remoteConnections).toEqual([{ id: 4, host: 'files.example.lan', port: 445, username: 'media', shares: ['Media'] }])
    expect(snapshot.localShares).toEqual([{ id: 7, name: 'Photos', anonymous: true }])
    expect(snapshot.events).toEqual([])
    expect(snapshot.availability.eventStore).toBe(true)
    expect(snapshot.availability.events).toBe(false)
    const serialized = JSON.stringify(snapshot)
    expect(serialized).not.toContain('do-not-expose')
    expect(serialized).not.toContain('/mnt/private/remote')
    expect(serialized).not.toContain('/home/admin/private')
  })

  it('does not query the unstable legacy remote-tunnel proxy', async () => {
    await new LiveConnectService().getSnapshot()

    expect(apiRequestMock.mock.calls.map(([path]) => path)).not.toEqual(expect.arrayContaining([
      expect.stringContaining('/v1/zt/'),
    ]))
  })

  it('marks failed observation sources and their capability labels unavailable', async () => {
    apiRequestMock.mockRejectedValue(new Error('upstream unavailable'))

    const snapshot = await new LiveConnectService().getSnapshot()

    expect(snapshot.availability).toEqual({
      identity: false, interfaces: false, peers: false, remoteConnections: false, localShares: false,
      sambaRuntime: false, eventStore: false, events: false,
    })
    expect(snapshot.capabilities.slice(0, 3).every((capability) => capability.state === 'unavailable')).toBe(true)
  })

  it('does not rebrand the local-storage stored-event feed as connection telemetry', async () => {
    apiRequestMock.mockImplementation((path: string) => {
      if (path === '/v2/users/events') return Promise.resolve([{
        uuid: 'disk-1', source_id: 'local-storage', name: 'local-storage:disk:added',
        properties: '{"local-storage:path":"/dev/sda"}',
      }])
      if (path === '/v1/samba/shares/status') return Promise.resolve({})
      return Promise.resolve({ data: path === '/v1/sys/utilization' ? { net: [] } : [] })
    })

    const snapshot = await new LiveConnectService().getSnapshot()

    expect(snapshot.availability.eventStore).toBe(true)
    expect(snapshot.availability.events).toBe(false)
    expect(snapshot.events).toEqual([])
    expect(snapshot.warnings).toEqual([])
  })

  it('connects to another computer by what people paste as its address', async () => {
    expect(['10.0.0.5', ' \\\\nas\\media ', 'smb://nas.local/media', '//nas/x'].map(connectionHost)).toEqual(['10.0.0.5', 'nas', 'nas.local', 'nas'])
    apiRequestMock.mockResolvedValue({ data: { id: 9, host: 'nas', port: '445', username: 'bob', shares: ['media'] } })

    const service = new LiveConnectService()
    await expect(service.addRemoteConnection({ host: '\\\\nas\\media', username: 'bob', password: 'secret' })).resolves.toMatchObject({ id: 9, shares: ['media'] })
    const [path, options] = apiRequestMock.mock.calls[0]
    expect(path).toBe('/v1/samba/connections')
    expect(JSON.parse(options.body)).toEqual({ host: 'nas', username: 'bob', password: 'secret', port: '445' })

    apiRequestMock.mockRejectedValue(new ApiError('Record already exists', 500))
    await expect(service.addRemoteConnection({ host: 'nas', username: 'bob', password: '' })).rejects.toThrow('already has a connection to nas')
  })
})
