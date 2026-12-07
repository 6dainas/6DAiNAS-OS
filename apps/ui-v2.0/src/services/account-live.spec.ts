import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number, public payload?: unknown) { super(message) }
  },
}))

import { fetchAvatar, getProfile, updateProfile, uploadAvatar } from './account'

const serverUser = {
  id: 1, username: 'owner', nickname: 'Nas Owner', email: '', role: 'admin',
  avatar: '/var/lib/6dainas/db/1/avatar.png', description: '',
}

describe('account service', () => {
  beforeEach(() => apiRequestMock.mockReset())

  it('reads the current profile and reports whether an avatar exists', async () => {
    apiRequestMock.mockResolvedValue({ success: 200, data: serverUser })

    await expect(getProfile()).resolves.toEqual({
      id: 1, username: 'owner', nickname: 'Nas Owner', email: '', role: 'admin', hasAvatar: true,
    })
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/users/current')
  })

  it('rejects profile responses that are not a user', async () => {
    apiRequestMock.mockResolvedValue({ success: 200, data: { id: '1' } })
    await expect(getProfile()).rejects.toThrow('not recognised')
  })

  it('sends only the profile fields PutUserInfo accepts', async () => {
    apiRequestMock.mockResolvedValue({ success: 200, data: { ...serverUser, nickname: 'New name' } })

    const profile = await updateProfile({ nickname: 'New name', username: '' })

    expect(profile.nickname).toBe('New name')
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/users/current', { method: 'PUT', body: JSON.stringify({ nickname: 'New name' }) })
    const body = JSON.parse(apiRequestMock.mock.calls[0][1].body)
    expect(Object.keys(body)).not.toEqual(expect.arrayContaining(['id', 'role', 'avatar', 'password']))
  })

  it('explains a taken username', async () => {
    const { ApiError } = await import('./http')
    apiRequestMock.mockImplementationOnce(async () => {
      throw new ApiError('x', 400, { success: 400, message: 'User already exists' })
    })
    await expect(updateProfile({ username: 'taken' })).rejects.toThrow('already taken')
  })

  it('uploads the avatar as a PNG data URL and refuses anything else', async () => {
    apiRequestMock.mockResolvedValue({ success: 200, data: serverUser })
    const png = 'data:image/png;base64,iVBORw0KGgo='

    await uploadAvatar(png)
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/users/avatar', { method: 'PUT', body: JSON.stringify({ file: png }) })

    await expect(uploadAvatar('data:image/jpeg;base64,/9j/4AAQ')).rejects.toThrow('PNG')
    expect(apiRequestMock).toHaveBeenCalledTimes(1)
  })

  it('fetches the avatar image as an authenticated blob', async () => {
    apiRequestMock.mockResolvedValueOnce(new Blob(['x'], { type: 'image/png' }))
    await expect(fetchAvatar()).resolves.toBeInstanceOf(Blob)
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/users/avatar', { responseType: 'blob' })

    apiRequestMock.mockResolvedValueOnce(new Blob(['{}'], { type: 'application/json' }))
    await expect(fetchAvatar()).rejects.toThrow('not an image')
  })
})
