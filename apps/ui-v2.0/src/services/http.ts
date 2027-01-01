import { tokenStore, type TokenBundle } from './token-store'
import { t } from '@/i18n'

interface ApiEnvelope<T> {
  success?: number
  message?: string
  data: T
}

interface RefreshResponse {
  access_token: string
  refresh_token: string
  expires_at?: number
}

interface RequestOptions extends RequestInit {
  auth?: boolean
  retryOnUnauthorized?: boolean
  timeoutMs?: number
  responseType?: 'auto' | 'blob'
}

export class ApiError extends Error {
  constructor(
    message: string,
    public readonly status: number,
    public readonly payload?: unknown,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

let refreshInFlight: Promise<boolean> | null = null

function apiBaseUrl(): string {
  return (import.meta.env.VITE_API_BASE_URL ?? '').replace(/\/$/, '')
}

export function apiUrl(path: string): string {
  return `${apiBaseUrl()}${path}`
}

function language(): string {
  return (localStorage.getItem('lang') || navigator.language || 'en-US').toLowerCase().replace('-', '_')
}

async function parseResponse(response: Response): Promise<unknown> {
  if (response.status === 204) return undefined
  const contentType = response.headers.get('content-type') ?? ''
  if (contentType.includes('json')) return response.json()
  return response.text()
}

async function refreshSession(): Promise<boolean> {
  if (refreshInFlight) return refreshInFlight

  refreshInFlight = (async () => {
    const refreshToken = tokenStore.refreshToken()
    if (!refreshToken) return false

    try {
      const response = await fetch(`${apiBaseUrl()}/v1/users/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: refreshToken }),
      })
      const payload = await parseResponse(response) as ApiEnvelope<RefreshResponse>
      if (!response.ok || payload.success !== 200 || !payload.data?.access_token) return false

      tokenStore.save({
        accessToken: payload.data.access_token,
        refreshToken: payload.data.refresh_token,
        expiresAt: payload.data.expires_at,
      })
      return true
    } catch {
      return false
    }
  })().finally(() => {
    refreshInFlight = null
  })

  return refreshInFlight
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const {
    auth = true,
    retryOnUnauthorized = true,
    timeoutMs = 15_000,
    responseType = 'auto',
    headers: inputHeaders,
    signal: callerSignal,
    ...requestInit
  } = options

  const headers = new Headers(inputHeaders)
  if (!headers.has('Content-Type') && requestInit.body && !(requestInit.body instanceof FormData)) {
    headers.set('Content-Type', 'application/json')
  }
  headers.set('Language', language())

  const accessToken = tokenStore.accessToken()
  if (auth && accessToken) headers.set('Authorization', accessToken)

  const controller = new AbortController()
  let timedOut = false
  const abortFromCaller = () => controller.abort()
  if (callerSignal?.aborted) controller.abort()
  else callerSignal?.addEventListener('abort', abortFromCaller, { once: true })
  const timeout = window.setTimeout(() => {
    timedOut = true
    controller.abort()
  }, timeoutMs)

  try {
    const response = await fetch(`${apiBaseUrl()}${path}`, {
      ...requestInit,
      headers,
      signal: controller.signal,
    })

    if (response.status === 401 && auth && retryOnUnauthorized && await refreshSession()) {
      return apiRequest<T>(path, { ...options, retryOnUnauthorized: false })
    }

    const payload = responseType === 'blob' && response.ok ? await response.blob() : await parseResponse(response)
    if (!response.ok) {
      const message = typeof payload === 'object' && payload && 'message' in payload
        ? String(payload.message)
        : t('Request failed with status {status}', { status: response.status })
      if (response.status === 401) {
        tokenStore.clear()
        window.dispatchEvent(new CustomEvent('6dainas:session-expired'))
      }
      throw new ApiError(message, response.status, payload)
    }

    return payload as T
  } catch (error) {
    if (controller.signal.aborted) {
      if (callerSignal?.aborted && !timedOut) throw new ApiError(t('The request was cancelled.'), 499)
      throw new ApiError(t('The server did not respond in time.'), 408)
    }
    throw error
  } finally {
    window.clearTimeout(timeout)
    callerSignal?.removeEventListener('abort', abortFromCaller)
  }
}

export function saveTokens(tokens: TokenBundle): void {
  tokenStore.save(tokens)
}
