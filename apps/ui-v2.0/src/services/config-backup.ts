import { apiRequest } from './http'
import { t } from '@/i18n'

/**
 * Configuration backups (core-api route/v1/config_backup.go, #199). The
 * answer is checked before it reaches the page, so a changed backend fails
 * with a message instead of an empty card.
 */

export interface BackupSettings {
  enabled: boolean
  keep: number
  /** Mount point of another disk, or '' for the system disk. */
  destination: string
}

export interface ConfigBackup {
  id: string
  name: string
  createdAt: number
  size: number
  uploaded: boolean
  onDisk: boolean
}

export interface BackupState {
  /** '' when there was none yet. */
  result: '' | 'running' | 'ok' | 'failed'
  finishedAt: number
  lastSuccess: number
  message: string
}

export interface BackupOverview {
  settings: BackupSettings
  disks: Array<{ path: string; available: number }>
  backups: ConfigBackup[]
  running: '' | 'backup' | 'restore'
  lastBackup: BackupState
  lastRestore: BackupState
}

/** The NAS accepts requests up to this size (core-api fileaccess.MaxRequestBody). */
export const MAX_UPLOAD_BYTES = 60 * 1024 * 1024
const TRANSFER_MS = 10 * 60_000

type JsonRecord = Record<string, unknown>

function record(value: unknown): JsonRecord {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error(t('The NAS returned an unexpected backup response.'))
  return value as JsonRecord
}

function list(value: unknown): JsonRecord[] {
  if (!Array.isArray(value)) throw new Error(t('The NAS returned an unexpected backup response.'))
  return value.map(record)
}

const text = (value: unknown): string => (typeof value === 'string' ? value : '')
const number = (value: unknown): number => (typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : 0)

function oneOf<T extends string>(value: unknown, allowed: readonly T[]): T | '' {
  return allowed.includes(value as T) ? value as T : ''
}

function state(value: unknown): BackupState {
  const source = record(value)
  return {
    result: oneOf(source.result, ['running', 'ok', 'failed']),
    finishedAt: number(source.finished_at),
    lastSuccess: number(source.last_success),
    message: text(source.message),
  }
}

export async function getBackupOverview(): Promise<BackupOverview> {
  const data = record(record(await apiRequest<unknown>('/v1/backup')).data)
  const settings = record(data.settings)
  if (typeof settings.enabled !== 'boolean' || !number(settings.keep)) throw new Error(t('The NAS returned unexpected backup settings.'))
  return {
    settings: { enabled: settings.enabled, keep: number(settings.keep), destination: text(settings.destination) },
    disks: list(data.disks).map((disk) => ({ path: text(disk.path), available: number(disk.available) })),
    backups: list(data.backups).map((backup) => ({
      id: text(backup.id),
      name: text(backup.name),
      createdAt: number(backup.created_at),
      size: number(backup.size),
      uploaded: backup.uploaded === true,
      onDisk: backup.on_disk === true,
    })),
    running: oneOf(data.running, ['backup', 'restore']),
    lastBackup: state(data.last_backup),
    lastRestore: state(data.last_restore),
  }
}

export async function saveBackupSettings(settings: BackupSettings): Promise<void> {
  await apiRequest('/v1/backup/settings', { method: 'PUT', body: JSON.stringify(settings) })
}

export async function startBackup(): Promise<void> {
  await apiRequest('/v1/backup', { method: 'POST' })
}

export async function startRestore(id: string): Promise<void> {
  await apiRequest('/v1/backup/restore', { method: 'POST', body: JSON.stringify({ id }) })
}

export function downloadBackup(id: string): Promise<Blob> {
  return apiRequest<Blob>(`/v1/backup/archive?id=${encodeURIComponent(id)}`, { responseType: 'blob', timeoutMs: TRANSFER_MS })
}

export async function uploadBackup(file: File): Promise<void> {
  if (file.size > MAX_UPLOAD_BYTES) {
    throw new Error(t('This file is too large to upload. Copy it to the folder 6dainas-os-backups on a disk of this NAS and choose that disk under “Save to”.'))
  }
  const body = new FormData()
  body.append('file', file)
  await apiRequest('/v1/backup/upload', { method: 'POST', body, timeoutMs: TRANSFER_MS })
}
