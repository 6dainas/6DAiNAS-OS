import { apiRequest } from './http'
import type { PowerAction, SystemUpdateProgress, SystemVersionInfo } from '@/types/system-settings'
import { t } from '@/i18n'

/**
 * System settings that the released UI keeps in its top-bar Settings popover:
 * update, Web UI port, USB auto-mount and power. Every response is validated
 * before it reaches the page so a changed backend contract fails loudly.
 */

/** Written by core-api (service/system.go systemUpgradeLogPath) and the updater. */
export const SYSTEM_UPGRADE_LOG_PATH = '/var/log/6dainas-os/upgrade.log'

const UPDATE_SUCCESS_MARKERS = ['casaos upgrade successfully', '6dainas-os upgrade successfully']
const UPDATE_FAILURE_MARKERS = ['casaos upgrade failed', '6dainas-os upgrade failed', 'refused:']

function record(value: unknown, label: string): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error(t('{label} is invalid.', { label }))
  return value as Record<string, unknown>
}

function envelopeData(payload: unknown, label: string): unknown {
  const envelope = record(payload, t('{label} response', { label }))
  if (!('data' in envelope)) throw new Error(t('{label} response is missing data.', { label }))
  return envelope.data
}

function text(value: unknown, label: string, allowEmpty = false): string {
  if (typeof value !== 'string' || (!allowEmpty && !value.trim())) throw new Error(t('{label} is invalid.', { label }))
  return value
}

export function isValidPort(value: number): boolean {
  return Number.isInteger(value) && value >= 1 && value <= 65_535
}

function parsePort(value: unknown, label: string): number {
  const port = typeof value === 'number' ? value : typeof value === 'string' && /^\d+$/.test(value.trim()) ? Number(value) : Number.NaN
  if (!isValidPort(port)) throw new Error(t('{label} is invalid.', { label }))
  return port
}

/** GET /v1/sys/version (core-api route/v1/system.go GetSystemCheckVersion). */
export async function getSystemVersion(): Promise<SystemVersionInfo> {
  const data = record(envelopeData(await apiRequest<unknown>('/v1/sys/version'), 'System version'), 'System version data')
  const currentVersion = text(data.current_version, 'Current version')
  if (typeof data.need_update !== 'boolean') throw new Error('Update availability is invalid.')
  const latest = data.version && typeof data.version === 'object' ? data.version as Record<string, unknown> : {}
  const latestVersion = typeof latest.version === 'string' ? latest.version.trim() : ''
  if (data.need_update && !latestVersion) throw new Error(t('The available update version is invalid.'))
  return {
    currentVersion,
    updateAvailable: data.need_update,
    latestVersion,
    releaseNotes: typeof latest.change_log === 'string' ? latest.change_log.trim() : '',
  }
}

/**
 * POST /v1/sys/update (core-api SystemUpdate). The backend schedules the
 * updater in a transient systemd unit and answers 409 when one already runs.
 */
export async function startSystemUpdate(): Promise<void> {
  const envelope = record(await apiRequest<unknown>('/v1/sys/update', { method: 'POST' }), 'System update response')
  if (envelope.success !== 200) throw new Error(typeof envelope.message === 'string' ? envelope.message : t('Unable to start the system update.'))
}

export function classifyUpdateLog(log: string): SystemUpdateProgress['state'] {
  const normalized = log.toLowerCase()
  if (UPDATE_FAILURE_MARKERS.some((marker) => normalized.includes(marker))) return 'failed'
  if (UPDATE_SUCCESS_MARKERS.some((marker) => normalized.includes(marker))) return 'succeeded'
  return 'running'
}

/** GET /v1/file/content?path=… (core-api route/v1/file.go GetFilerContent), as the release does. */
export async function getSystemUpdateProgress(): Promise<SystemUpdateProgress> {
  const query = new URLSearchParams({ path: SYSTEM_UPGRADE_LOG_PATH, timestamp: String(Date.now()) })
  const log = text(envelopeData(await apiRequest<unknown>(`/v1/file/content?${query}`), 'Update log'), 'Update log', true)
  return { state: classifyUpdateLog(log), log }
}

/** GET /v1/gateway/port (gateway route/management_route.go). */
export async function getGatewayPort(): Promise<number> {
  return parsePort(envelopeData(await apiRequest<unknown>('/v1/gateway/port'), t('Gateway port')), t('Gateway port'))
}

/** GET /v1/port/state/:port (core-api route/v1/system.go PortCheck): true when the TCP port is free. */
export async function isPortAvailable(port: number): Promise<boolean> {
  if (!isValidPort(port)) throw new Error(t('Port must be a whole number between 1 and 65535.'))
  const available = envelopeData(await apiRequest<unknown>(`/v1/port/state/${port}?type=tcp`), 'Port availability')
  if (typeof available !== 'boolean') throw new Error('Port availability is invalid.')
  return available
}

/** PUT /v1/gateway/port with { port: "<n>" } (gateway ChangePortRequest). */
export async function setGatewayPort(port: number): Promise<void> {
  if (!isValidPort(port)) throw new Error(t('Port must be a whole number between 1 and 65535.'))
  const envelope = record(await apiRequest<unknown>('/v1/gateway/port', {
    method: 'PUT',
    body: JSON.stringify({ port: String(port) }),
  }), 'Gateway port response')
  if (envelope.success !== 200) throw new Error(typeof envelope.message === 'string' ? envelope.message : t('Unable to change the Web UI port.'))
}

/** Builds the address of this page served from another gateway port. */
export function urlAtPort(port: number, location: Pick<Location, 'protocol' | 'hostname' | 'pathname' | 'search' | 'hash'> = window.location): string {
  const hostname = location.hostname.includes(':') ? `[${location.hostname}]` : location.hostname
  return `${location.protocol}//${hostname}:${port}${location.pathname}${location.search}${location.hash}`
}

/**
 * Returns true once the gateway answers on the new port. The probe is
 * cross-origin, so it only waits for any HTTP answer (opaque response).
 */
export async function probeGatewayPort(port: number, location: Pick<Location, 'protocol' | 'hostname'> = window.location): Promise<boolean> {
  const hostname = location.hostname.includes(':') ? `[${location.hostname}]` : location.hostname
  const controller = new AbortController()
  const timeout = window.setTimeout(() => controller.abort(), 2_500)
  try {
    await fetch(`${location.protocol}//${hostname}:${port}/v1/gateway/port`, { mode: 'no-cors', cache: 'no-store', signal: controller.signal })
    return true
  } catch {
    return false
  } finally {
    window.clearTimeout(timeout)
  }
}

/** Page navigation lives here so views stay testable (jsdom's Location is not stubbable). */
export function navigateTo(url: string): void {
  window.location.assign(url)
}

export function reloadPage(): void {
  window.location.reload()
}

/** GET /v1/usb/usb-auto-mount (storage-service route/v1/usb.go): data is "True" or "False". */
export async function getUsbAutoMount(): Promise<boolean> {
  const state = text(envelopeData(await apiRequest<unknown>('/v1/usb/usb-auto-mount'), t('USB auto-mount')), 'USB auto-mount state')
  if (state !== 'True' && state !== 'False') throw new Error('USB auto-mount state is invalid.')
  return state === 'True'
}

/** PUT /v1/usb/usb-auto-mount with { state: "on" | "off" }. */
export async function setUsbAutoMount(enabled: boolean): Promise<void> {
  const envelope = record(await apiRequest<unknown>('/v1/usb/usb-auto-mount', {
    method: 'PUT',
    body: JSON.stringify({ state: enabled ? 'on' : 'off' }),
  }), 'USB auto-mount response')
  if (envelope.success !== 200) throw new Error(typeof envelope.message === 'string' ? envelope.message : t('Unable to change USB auto-mount.'))
}

/** GET /v1/sys/hardware (core-api GetSystemHardwareInfo): board model, used for the Raspberry Pi USB boot warning. */
export async function getDeviceModel(): Promise<string> {
  const data = record(envelopeData(await apiRequest<unknown>('/v1/sys/hardware'), 'Hardware'), 'Hardware data')
  return typeof data.drive_model === 'string' ? data.drive_model : ''
}

/** PUT /v1/sys/state/:state (core-api PutSystemState): "restart" or "off". Returns the backend message. */
export async function setPowerState(action: PowerAction): Promise<string> {
  const path = action === 'shutdown' ? 'off' : 'restart'
  const envelope = record(await apiRequest<unknown>(`/v1/sys/state/${path}`, { method: 'PUT' }), 'Power response')
  if (envelope.success !== 200) throw new Error(typeof envelope.message === 'string' ? envelope.message : t('The power request was rejected.'))
  return typeof envelope.data === 'string' ? envelope.data : ''
}

/** GET /v1/users/status (user-service GetUserStatus, unauthenticated): true once the NAS is back and initialized. */
export async function isSystemOnline(): Promise<boolean> {
  const data = record(envelopeData(await apiRequest<unknown>('/v1/users/status', { auth: false, retryOnUnauthorized: false, timeoutMs: 5_000 }), 'System status'), 'System status data')
  return data.initialized === true
}
