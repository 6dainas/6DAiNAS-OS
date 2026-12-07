import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number, public payload?: unknown) { super(message) }
  },
}))

import {
  cachedSetupStatus,
  fetchSetupStatus,
  markSetupComplete,
  passwordStrength,
  registerFirstAccount,
  resetSetupStatusCache,
  validateNewAccount,
} from './setup'

describe('setup service', () => {
  beforeEach(() => {
    apiRequestMock.mockReset()
    resetSetupStatusCache()
  })

  it('reads the status anonymously and keeps the one-time key', async () => {
    apiRequestMock.mockResolvedValue({ success: 200, data: { initialized: false, key: 'k-123', gpus: 0 } })

    await expect(fetchSetupStatus()).resolves.toEqual({ initialized: false, key: 'k-123' })
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/users/status', expect.objectContaining({ auth: false, retryOnUnauthorized: false }))
  })

  it('rejects a status response with the wrong shape or without a setup key', async () => {
    apiRequestMock.mockResolvedValueOnce({ data: { initialized: 'no' } })
    await expect(fetchSetupStatus()).rejects.toThrow('not recognised')

    apiRequestMock.mockResolvedValueOnce({ data: { initialized: false, key: '' } })
    await expect(fetchSetupStatus()).rejects.toThrow('setup key')
  })

  it('caches the status for the app load and treats a failure as unknown', async () => {
    apiRequestMock.mockRejectedValue(new Error('offline'))
    await expect(cachedSetupStatus()).resolves.toBeNull()
    await expect(cachedSetupStatus()).resolves.toBeNull()
    expect(apiRequestMock).toHaveBeenCalledTimes(1)

    markSetupComplete()
    await expect(cachedSetupStatus()).resolves.toEqual({ initialized: true, key: '' })
  })

  it('registers with username, password and key only', async () => {
    apiRequestMock.mockResolvedValue({ success: 200, message: 'ok' })

    await registerFirstAccount('owner', 'long-enough', 'k-123')

    expect(apiRequestMock).toHaveBeenCalledWith('/v1/users/register', expect.objectContaining({
      method: 'POST',
      auth: false,
      body: JSON.stringify({ username: 'owner', password: 'long-enough', key: 'k-123' }),
    }))
  })

  it('turns user-service refusals into plain messages', async () => {
    const { ApiError } = await import('./http')
    apiRequestMock.mockRejectedValueOnce(new ApiError('x', 400, { success: 400, message: 'This device is already set up' }))
    await expect(registerFirstAccount('a', 'password1', 'k')).rejects.toThrow('already set up')

    apiRequestMock.mockRejectedValueOnce(new ApiError('x', 400, { success: 400, message: 'Key does not exist' }))
    await expect(registerFirstAccount('a', 'password1', 'k')).rejects.toThrow('setup session expired')

    apiRequestMock.mockResolvedValueOnce({ success: 10001, message: 'Password is too simple' })
    await expect(registerFirstAccount('a', 'password1', 'k')).rejects.toThrow('at least 8 characters')
  })

  it('validates the new account the way the user service does', () => {
    expect(validateNewAccount({ username: ' ', password: 'short', confirmation: 'other' })).toEqual({
      username: 'Enter a username.',
      password: 'Use at least 8 characters.',
      confirmation: 'The passwords do not match.',
    })
    expect(validateNewAccount({ username: 'x'.repeat(65), password: '12345678', confirmation: '12345678' }))
      .toEqual({ username: 'Use at most 64 characters.' })
    expect(validateNewAccount({ username: 'owner', password: '12345678', confirmation: '12345678' })).toEqual({})
    expect(passwordStrength('12345678')).toBe('weak')
    expect(passwordStrength('Correct-Horse-9')).toBe('strong')
  })
})
