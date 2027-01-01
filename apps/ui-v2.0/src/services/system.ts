import { ApiError, apiRequest } from './http'
import { tokenStore } from './token-store'
import { t } from '@/i18n'

/**
 * System terminal and log endpoints exposed by core-api:
 * - GET  /v1/sys/logs?line=N    (services/core-api/route/v1.go -> v1.GetCasaOSErrorLogs)
 * - POST /v1/sys/ssh-login      (services/core-api/route/v1.go -> v1.PostSshLogin)
 * - GET  /v1/sys/wsssh          (services/core-api/route/v1.go -> v1.WsSsh, WebSocket upgrade)
 * - GET  /v2/casaos/health/logs (services/core-api/api/casaos/openapi.yaml -> getHealthlogs, zip archive)
 */

interface ApiEnvelope<T> {
  success?: number
  message?: string
  data?: T
}

export interface SshCredentials {
  username: string
  password: string
  port: number
}

export interface LogArchive {
  blob: Blob
  fileName: string
}

export interface SystemService {
  getLogs(lines?: number): Promise<string>
  downloadLogArchive(): Promise<LogArchive>
  checkSshLogin(credentials: SshCredentials): Promise<void>
  terminalSocketUrl(size: { cols: number; rows: number }): string
  terminalLoginMessage(credentials: SshCredentials): string
}

export const LOG_LINE_OPTIONS = [100, 500, 2000] as const
const MAX_LOG_LINES = 2000

export function isValidSshPort(port: number): boolean {
  return Number.isInteger(port) && port >= 1 && port <= 65_535
}

function apiBaseUrl(): string {
  return (import.meta.env.VITE_API_BASE_URL ?? '').replace(/\/$/, '')
}

/** Resolves the WebSocket origin for the configured API base (or the current page). */
export function websocketOrigin(): string {
  const base = apiBaseUrl()
  if (/^https?:\/\//i.test(base)) {
    const url = new URL(base)
    return `${url.protocol === 'https:' ? 'wss:' : 'ws:'}//${url.host}${url.pathname.replace(/\/$/, '')}`
  }
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${protocol}//${window.location.host}${base}`
}

export class LiveSystemService implements SystemService {
  async getLogs(lines = 100): Promise<string> {
    const line = Math.max(1, Math.min(Math.trunc(lines) || 100, MAX_LOG_LINES))
    const response = await apiRequest<ApiEnvelope<unknown>>(`/v1/sys/logs?line=${line}`)
    if (!response || typeof response !== 'object' || typeof response.data !== 'string') {
      throw new ApiError(t('The system log response was not in the expected format.'), 502, response)
    }
    return response.data
  }

  async downloadLogArchive(): Promise<LogArchive> {
    const blob = await apiRequest<Blob>('/v2/casaos/health/logs', { responseType: 'blob', timeoutMs: 120_000 })
    if (!(blob instanceof Blob)) {
      throw new ApiError(t('The log archive response was not a file.'), 502)
    }
    const stamp = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19)
    return { blob, fileName: `6dainas-logs-${stamp}.zip` }
  }

  async checkSshLogin(credentials: SshCredentials): Promise<void> {
    try {
      await apiRequest<ApiEnvelope<unknown>>('/v1/sys/ssh-login', {
        method: 'POST',
        body: JSON.stringify({
          username: credentials.username,
          password: credentials.password,
          port: String(credentials.port),
        }),
      })
    } catch (error) {
      // The backend puts the human-readable reason in `data` rather than `message`.
      if (error instanceof ApiError && error.payload && typeof error.payload === 'object') {
        const detail = (error.payload as ApiEnvelope<unknown>).data
        if (typeof detail === 'string' && detail) throw new ApiError(detail, error.status, undefined)
      }
      throw error
    }
  }

  /**
   * WsSsh authenticates the WebSocket with the browser session cookie (set at sign-in; a browser
   * cannot attach an Authorization header to a WebSocket) and takes the SSH credentials from the
   * first message, so no secret ever appears in the URL (#18). The URL carries only the size.
   */
  terminalSocketUrl(size: { cols: number; rows: number }): string {
    const params = new URLSearchParams({
      cols: String(Math.max(1, Math.trunc(size.cols))),
      rows: String(Math.max(1, Math.trunc(size.rows))),
    })
    return `${websocketOrigin()}/v1/sys/wsssh?${params.toString()}`
  }

  /** The first message WsSsh reads: `{type:"login", username, password, port}`. */
  terminalLoginMessage(credentials: SshCredentials): string {
    return JSON.stringify({
      type: 'login',
      username: credentials.username,
      password: credentials.password,
      port: String(credentials.port),
    })
  }
}

export const systemService: SystemService = new LiveSystemService()
