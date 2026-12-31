import { beforeEach, describe, expect, it, vi } from 'vitest'
import { changePassword } from './settings'

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('changePassword', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('keeps the new session tokens, because the old ones are revoked', async () => {
    localStorage.setItem('access_token', 'old-token')
    localStorage.setItem('refresh_token', 'old-refresh')
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(jsonResponse({
      success: 200,
      data: { user: { id: 1 }, token: { access_token: 'new-token', refresh_token: 'new-refresh', expires_at: 456 } },
    }))

    await changePassword('old-password', 'new-password')

    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(new Headers(fetchMock.mock.calls[0]?.[1]?.headers).get('Authorization')).toBe('old-token')
    expect(localStorage.getItem('access_token')).toBe('new-token')
    expect(localStorage.getItem('refresh_token')).toBe('new-refresh')
    expect(localStorage.getItem('expires_at')).toBe('456')
  })

  it('leaves the tokens alone when the reply has none', async () => {
    localStorage.setItem('access_token', 'old-token')
    localStorage.setItem('refresh_token', 'old-refresh')
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(jsonResponse({ success: 200, data: null }))

    await changePassword('old-password', 'new-password')

    expect(localStorage.getItem('access_token')).toBe('old-token')
  })
})
