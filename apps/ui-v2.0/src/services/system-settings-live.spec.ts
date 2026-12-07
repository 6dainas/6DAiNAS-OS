import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number) { super(message) }
  },
}))

import {
  SYSTEM_UPGRADE_LOG_PATH,
  classifyUpdateLog,
  getDeviceModel,
  getGatewayPort,
  getSystemUpdateProgress,
  getSystemVersion,
  getUsbAutoMount,
  isPortAvailable,
  isSystemOnline,
  probeGatewayPort,
  setGatewayPort,
  setPowerState,
  setUsbAutoMount,
  startSystemUpdate,
  urlAtPort,
} from './system-settings'

const ok = (data?: unknown) => ({ success: 200, message: 'ok', ...(data === undefined ? {} : { data }) })

describe('system settings service', () => {
  beforeEach(() => apiRequestMock.mockReset())
  afterEach(() => vi.unstubAllGlobals())

  it('parses the version check, including release notes for an available update', async () => {
    apiRequestMock.mockResolvedValue(ok({ need_update: true, current_version: '0.6.0', version: { version: '0.6.1', change_log: '## Fixes\n- USB' } }))
    await expect(getSystemVersion()).resolves.toEqual({ currentVersion: '0.6.0', updateAvailable: true, latestVersion: '0.6.1', releaseNotes: '## Fixes\n- USB' })
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/sys/version')
  })

  it('reports up to date when the backend has no newer release', async () => {
    apiRequestMock.mockResolvedValue(ok({ need_update: false, current_version: '0.6.1', version: { version: '0.6.1', change_log: '' } }))
    await expect(getSystemVersion()).resolves.toMatchObject({ updateAvailable: false, releaseNotes: '' })
  })

  it('rejects malformed version responses', async () => {
    apiRequestMock.mockResolvedValue(ok({ need_update: 'yes', current_version: '0.6.0' }))
    await expect(getSystemVersion()).rejects.toThrow('Update availability is invalid')
    apiRequestMock.mockResolvedValue(ok({ need_update: true, current_version: '0.6.0', version: {} }))
    await expect(getSystemVersion()).rejects.toThrow('available update version is invalid')
    apiRequestMock.mockResolvedValue(ok({ need_update: false }))
    await expect(getSystemVersion()).rejects.toThrow('Current version is invalid')
  })

  it('starts the update with POST /v1/sys/update', async () => {
    apiRequestMock.mockResolvedValue(ok())
    await startSystemUpdate()
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/sys/update', { method: 'POST' })
  })

  it('reads and classifies the upgrade log', async () => {
    apiRequestMock.mockResolvedValue(ok('Downloading\nOK CasaOS upgrade successfully\n'))
    await expect(getSystemUpdateProgress()).resolves.toMatchObject({ state: 'succeeded' })
    const path = apiRequestMock.mock.calls[0][0] as string
    expect(path.startsWith('/v1/file/content?')).toBe(true)
    expect(new URLSearchParams(path.split('?')[1]).get('path')).toBe(SYSTEM_UPGRADE_LOG_PATH)

    expect(classifyUpdateLog('step 1\nstep 2')).toBe('running')
    expect(classifyUpdateLog('- FAILED CasaOS upgrade failed')).toBe('failed')
    expect(classifyUpdateLog('update to 0.6.1 refused: checksum mismatch')).toBe('failed')
    expect(classifyUpdateLog('6DAiNAS-OS upgrade successfully')).toBe('succeeded')

    apiRequestMock.mockResolvedValue(ok({ not: 'text' }))
    await expect(getSystemUpdateProgress()).rejects.toThrow('Update log is invalid')
  })

  it('validates the gateway port and sends it as a string', async () => {
    apiRequestMock.mockResolvedValue(ok('8080'))
    await expect(getGatewayPort()).resolves.toBe(8080)
    apiRequestMock.mockResolvedValue(ok('70000'))
    await expect(getGatewayPort()).rejects.toThrow('Gateway port is invalid')

    apiRequestMock.mockResolvedValue(ok())
    await setGatewayPort(8081)
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v1/gateway/port', { method: 'PUT', body: JSON.stringify({ port: '8081' }) })
    await expect(setGatewayPort(0)).rejects.toThrow('between 1 and 65535')
  })

  it('checks whether a port is free', async () => {
    apiRequestMock.mockResolvedValue(ok(false))
    await expect(isPortAvailable(445)).resolves.toBe(false)
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/port/state/445?type=tcp')
    apiRequestMock.mockResolvedValue(ok('true'))
    await expect(isPortAvailable(445)).rejects.toThrow('Port availability is invalid')
  })

  it('builds the page URL at another port and probes it', async () => {
    const location = { protocol: 'http:', hostname: '10.0.0.6', pathname: '/ui-v2/', search: '', hash: '#/settings' }
    expect(urlAtPort(8081, location)).toBe('http://10.0.0.6:8081/ui-v2/#/settings')
    expect(urlAtPort(81, { ...location, hostname: 'fe80::1' })).toBe('http://[fe80::1]:81/ui-v2/#/settings')

    const fetchMock = vi.fn().mockResolvedValue(new Response(null))
    vi.stubGlobal('fetch', fetchMock)
    await expect(probeGatewayPort(8081, location)).resolves.toBe(true)
    expect(fetchMock.mock.calls[0][0]).toBe('http://10.0.0.6:8081/v1/gateway/port')
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))
    await expect(probeGatewayPort(8081, location)).resolves.toBe(false)
  })

  it('reads and toggles USB auto-mount', async () => {
    apiRequestMock.mockResolvedValue(ok('True'))
    await expect(getUsbAutoMount()).resolves.toBe(true)
    apiRequestMock.mockResolvedValue(ok('maybe'))
    await expect(getUsbAutoMount()).rejects.toThrow('USB auto-mount state is invalid')

    apiRequestMock.mockResolvedValue(ok())
    await setUsbAutoMount(false)
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v1/usb/usb-auto-mount', { method: 'PUT', body: JSON.stringify({ state: 'off' }) })
  })

  it('reads the device model', async () => {
    apiRequestMock.mockResolvedValue(ok({ drive_model: 'Raspberry Pi 4 Model B', arch: 'arm64' }))
    await expect(getDeviceModel()).resolves.toBe('Raspberry Pi 4 Model B')
  })

  it('maps power actions to /v1/sys/state/:state', async () => {
    apiRequestMock.mockResolvedValue(ok('The operation will be completed shortly.'))
    await expect(setPowerState('shutdown')).resolves.toBe('The operation will be completed shortly.')
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v1/sys/state/off', { method: 'PUT' })
    await setPowerState('restart')
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v1/sys/state/restart', { method: 'PUT' })

    apiRequestMock.mockResolvedValue({ success: 500, message: 'denied' })
    await expect(setPowerState('restart')).rejects.toThrow('denied')
  })

  it('detects when the NAS is back online without sending credentials', async () => {
    apiRequestMock.mockResolvedValue(ok({ initialized: true, key: '', gpus: 0 }))
    await expect(isSystemOnline()).resolves.toBe(true)
    expect(apiRequestMock.mock.calls[0][1]).toMatchObject({ auth: false })
  })
})
