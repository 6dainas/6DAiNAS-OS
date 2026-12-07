import { beforeEach, describe, expect, it, vi } from 'vitest'
import { apiRequest } from './http'

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('apiRequest', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('refreshes one expired session and retries with the new access token', async () => {
    localStorage.setItem('access_token', 'expired-token')
    localStorage.setItem('refresh_token', 'refresh-token')
    const fetchMock = vi.spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(jsonResponse({ message: 'Unauthorized' }, 401))
      .mockResolvedValueOnce(jsonResponse({
        success: 200,
        data: { access_token: 'new-token', refresh_token: 'new-refresh', expires_at: 123 },
      }))
      .mockResolvedValueOnce(jsonResponse({ success: 200, data: { value: 'live' } }))

    const response = await apiRequest<{ data: { value: string } }>('/v1/sys/utilization')

    expect(response.data.value).toBe('live')
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(new Headers(fetchMock.mock.calls[2]?.[1]?.headers).get('Authorization')).toBe('new-token')
    expect(localStorage.getItem('refresh_token')).toBe('new-refresh')
  })

  it('keeps the browser-generated multipart boundary and returns authenticated blobs', async () => {
    localStorage.setItem('access_token', 'valid-token')
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(new Response('file-data', {
      status: 200, headers: { 'Content-Type': 'application/octet-stream' },
    }))
    const form = new FormData()
    form.append('file', new File(['data'], 'file.txt'))

    const result = await apiRequest<Blob>('/v1/file-manager/upload', { method: 'POST', body: form, responseType: 'blob' })

    const headers = new Headers(fetchMock.mock.calls[0]?.[1]?.headers)
    expect(headers.get('Content-Type')).toBeNull()
    expect(headers.get('Authorization')).toBe('valid-token')
    expect(result.size).toBe(9)
    expect(result.type).toBe('application/octet-stream')
  })

  it('composes a caller AbortSignal and reports an intentional cancellation separately', async () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation((_input, init) => new Promise((_resolve, reject) => {
      init?.signal?.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')), { once: true })
    }))
    const controller = new AbortController()
    const request = apiRequest('/v1/copilot/chat', { method: 'POST', signal: controller.signal, timeoutMs: 1_000 })
    controller.abort()

    await expect(request).rejects.toMatchObject({ status: 499 })
    expect(fetchMock.mock.calls[0]?.[1]?.signal).not.toBe(controller.signal)
    expect(fetchMock.mock.calls[0]?.[1]?.signal?.aborted).toBe(true)
  })

  it('reports its own deadline as a timeout rather than a caller cancellation', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation((_input, init) => new Promise((_resolve, reject) => {
      init?.signal?.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')), { once: true })
    }))

    const request = apiRequest('/v1/copilot/chat', { method: 'POST', timeoutMs: 1 })
    await expect(request).rejects.toMatchObject({ status: 408 })
  })
})
