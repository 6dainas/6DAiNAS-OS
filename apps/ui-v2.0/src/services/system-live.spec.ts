import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number, public payload?: unknown) {
      super(message)
    }
  },
}))

import { ApiError } from './http'
import { isValidSshPort, LiveSystemService } from './system'

describe('LiveSystemService', () => {
  beforeEach(() => {
    apiRequestMock.mockReset()
    localStorage.clear()
  })

  it('reads the core-api log envelope and clamps the requested line count', async () => {
    apiRequestMock.mockResolvedValue({ success: 200, message: 'ok', data: 'line one\nline two' })

    await expect(new LiveSystemService().getLogs(50_000)).resolves.toBe('line one\nline two')
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/sys/logs?line=2000')
  })

  it('rejects a log response that does not carry a string payload', async () => {
    apiRequestMock.mockResolvedValue({ success: 200, data: { unexpected: true } })

    await expect(new LiveSystemService().getLogs()).rejects.toThrow('expected format')
  })

  it('downloads the log archive with header authentication instead of a token URL', async () => {
    apiRequestMock.mockResolvedValue(new Blob(['zip']))

    const archive = await new LiveSystemService().downloadLogArchive()

    expect(apiRequestMock).toHaveBeenCalledWith('/v2/casaos/health/logs', expect.objectContaining({ responseType: 'blob' }))
    expect(archive.fileName).toMatch(/^6dainas-logs-.*\.zip$/)
  })

  it('posts SSH credentials with the port as a string and surfaces the backend reason', async () => {
    apiRequestMock.mockResolvedValueOnce({ success: 200 })
    await new LiveSystemService().checkSshLogin({ username: 'admin', password: 's3cret', port: 2222 })
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/sys/ssh-login', {
      method: 'POST',
      body: JSON.stringify({ username: 'admin', password: 's3cret', port: '2222' }),
    })

    apiRequestMock.mockRejectedValueOnce(new ApiError('Bad Request', 400, {
      success: 400, message: 'client error', data: 'Please check if the username and port are correct',
    }))
    await expect(new LiveSystemService().checkSshLogin({ username: 'admin', password: 'bad', port: 22 }))
      .rejects.toThrow('Please check if the username and port are correct')
  })

  it('keeps credentials and tokens out of the WebSocket URL', () => {
    localStorage.setItem('access_token', 'jwt-token')
    const url = new URL(new LiveSystemService().terminalSocketUrl({ cols: 120.6, rows: 30 }))

    expect(url.protocol).toBe('ws:')
    expect(url.pathname).toBe('/v1/sys/wsssh')
    expect(url.searchParams.get('cols')).toBe('120')
    expect(url.searchParams.get('rows')).toBe('30')
    for (const secret of ['password', 'username', 'token', 'port']) expect(url.searchParams.has(secret)).toBe(false)
  })

  it('sends the SSH login as the first message in the WsSsh format', () => {
    const message = JSON.parse(new LiveSystemService().terminalLoginMessage({ username: 'admin', password: 'p&ss', port: 22 }))
    expect(message).toEqual({ type: 'login', username: 'admin', password: 'p&ss', port: '22' })
  })

  it('validates SSH ports', () => {
    expect(isValidSshPort(22)).toBe(true)
    expect(isValidSshPort(0)).toBe(false)
    expect(isValidSshPort(70_000)).toBe(false)
    expect(isValidSshPort(22.5)).toBe(false)
  })
})
