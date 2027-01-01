import { asSentence } from '@/utils/sentence'
import { ApiError, apiRequest } from './http'
import type {
  CreateStorageRequest,
  RaidPool,
  StorageDrive,
  StorageMergeState,
  StorageSnapshot,
  StorageVolume,
} from '@/types/storage'
import { t } from '@/i18n'

/**
 * Storage Manager contracts (release UI parity, apps/ui/src/service/{storage,disks,local_storage}.js):
 *   GET    /v1/storage?system=show      storage-service route/v1.go  GetStorageList
 *   POST   /v1/storage                  storage-service route/v1.go  PostAddStorage
 *   PUT    /v1/storage                  storage-service route/v1.go  PutFormatStorage
 *   GET    /v1/disks                    storage-service route/v1.go  GetDiskList
 *   GET    /v1/disks/pools              storage-service route/v1.go  GetStoragePools
 *   DELETE /v1/disks                    storage-service route/v1.go  DeleteDisksUmount
 *   DELETE /v1/disks/usb                storage-service route/v1.go  DeleteDiskUSB
 *   GET    /v2/local_storage/merge      storage-service api/local_storage/openapi.yaml (route/v2/merge.go)
 *   POST   /v2/local_storage/merge
 *   GET    /v2/local_storage/merge/init
 *   POST   /v2/local_storage/merge/init
 */

export const MERGE_MOUNT_POINT = '/DATA'
export const STORAGE_NAME_PATTERN = /^[A-Za-z0-9_]{1,32}$/

const LONG_OPERATION_MS = 180_000

type JsonRecord = Record<string, unknown>

export interface StorageService {
  getSnapshot(): Promise<StorageSnapshot>
  createStorage(request: CreateStorageRequest): Promise<void>
  formatStorage(volume: StorageVolume): Promise<void>
  removeStorage(volume: StorageVolume): Promise<void>
  ejectDrive(drive: StorageDrive): Promise<void>
  mergeStorages(sourceUuids: string[]): Promise<void>
}

function isRecord(value: unknown): value is JsonRecord {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : ''
}

function bytes(value: unknown): number {
  const number = typeof value === 'number' ? value : typeof value === 'string' && value.trim() ? Number(value) : Number.NaN
  return Number.isFinite(number) && number >= 0 ? number : 0
}

function percentOf(used: number, total: number): number {
  if (total <= 0) return 0
  return Math.min(100, Math.max(0, Math.round((used / total) * 100)))
}

function rethrowUnauthorized(reason: unknown): void {
  if (reason instanceof ApiError && reason.status === 401) throw reason
}

/** v1 handlers answer with { success, message, data }; success other than 200 is a failure even on HTTP 200. */
function assertEnvelope(payload: unknown, label: string): JsonRecord {
  if (!isRecord(payload)) throw new Error(t('The storage service returned an unexpected {label} response.', { label }))
  if (payload.success !== undefined && payload.success !== 200) {
    throw new Error(text(payload.message) || t('The {label} request failed.', { label }))
  }
  return payload
}

export function validStorageName(value: string): string {
  const name = value.trim()
  if (!STORAGE_NAME_PATTERN.test(name)) {
    throw new Error(t('Use 1 to 32 letters, numbers or underscores for the storage name.'))
  }
  return name
}

export function parseStorageList(payload: unknown, mergeSources: string[] = []): { volumes: StorageVolume[]; interfaces: Map<string, string>; ignored: number } {
  const envelope = assertEnvelope(payload, t('storage list'))
  if (!Array.isArray(envelope.data)) throw new Error(t('The storage service returned an unexpected storage list response.'))
  const merged = new Set(mergeSources)
  const interfaces = new Map<string, string>()
  const volumes: StorageVolume[] = []
  let ignored = 0

  for (const group of envelope.data) {
    if (!isRecord(group) || !Array.isArray(group.children)) { ignored += 1; continue }
    const diskPath = text(group.path)
    const diskModel = text(group.disk_name)
    const bus = text(group.type)
    if (diskPath && bus) interfaces.set(diskPath, bus)
    for (const child of group.children) {
      if (!isRecord(child)) { ignored += 1; continue }
      const path = text(child.path)
      const mountPoint = text(child.mount_point)
      if (!path || !mountPoint.startsWith('/')) { ignored += 1; continue }
      const size = bytes(child.size)
      const available = Math.min(bytes(child.avail), size || Number.POSITIVE_INFINITY)
      const reportedUsed = bytes(child.used)
      const used = reportedUsed || Math.max(0, size - available)
      const uuid = text(child.uuid)
      volumes.push({
        id: uuid || path,
        uuid,
        name: text(child.label) || mountPoint.split('/').filter(Boolean).pop() || path,
        fsType: text(child.type),
        path,
        mountPoint,
        diskPath,
        diskModel,
        deviceName: text(child.drive_name),
        isSystem: diskModel === 'System',
        persistedIn: text(child.persisted_in),
        merged: Boolean(uuid) && merged.has(uuid),
        size,
        used,
        available,
        percent: percentOf(used, size),
      })
    }
  }

  volumes.sort((left, right) => Number(right.isSystem) - Number(left.isSystem) || left.name.localeCompare(right.name, undefined, { numeric: true }))
  return { volumes, interfaces, ignored }
}

function parseHealthProblem(value: unknown): StorageDrive['healthProblem'] {
  if (!isRecord(value) || !text(value.message)) return undefined
  return { severity: value.severity === 'critical' ? 'critical' : 'warning', message: text(value.message) }
}

function parseDrive(value: unknown, unused: boolean, interfaces: Map<string, string>): StorageDrive | undefined {
  if (!isRecord(value)) return undefined
  const path = text(value.path)
  const name = text(value.name)
  if (!path || !name) return undefined
  const diskType = text(value.disk_type).toUpperCase()
  const health = typeof value.health === 'boolean' ? String(value.health) : text(value.health).toLowerCase()
  const temperature = bytes(value.temperature)
  const model = text(value.model)
  const bus = interfaces.get(path) || (diskType === 'USB' ? 'usb' : diskType === 'MMC' ? 'mmc' : '')
  return {
    id: path,
    name,
    path,
    model: model || t('Unknown model'),
    serial: text(value.serial),
    size: bytes(value.size),
    diskType: diskType || t('Unknown'),
    interface: bus ? bus.toUpperCase() : '',
    healthy: health === 'true' ? true : health === 'false' ? false : undefined,
    healthProblem: parseHealthProblem(value.health_problem),
    healthCheckedAt: text(value.health_checked_at) || undefined,
    temperatureC: temperature > 0 ? temperature : undefined,
    partitions: Math.round(bytes(value.children_number)),
    isSystem: model === 'System',
    unused,
    needsFormat: value.need_format === true,
    supported: value.supported !== false,
  }
}

export function parseDiskList(payload: unknown, interfaces = new Map<string, string>()): { drives: StorageDrive[]; unusedDrives: StorageDrive[]; ignored: number } {
  const envelope = assertEnvelope(payload, t('drive list'))
  const data = envelope.data
  if (!isRecord(data) || !Array.isArray(data.disks) || (data.avail !== undefined && data.avail !== null && !Array.isArray(data.avail))) {
    throw new Error(t('The storage service returned an unexpected drive list response.'))
  }
  const availPaths = new Set((Array.isArray(data.avail) ? data.avail : []).map((item) => isRecord(item) ? text(item.path) : '').filter(Boolean))
  let ignored = 0
  const drives: StorageDrive[] = []
  for (const item of data.disks) {
    const drive = parseDrive(item, isRecord(item) && availPaths.has(text(item.path)), interfaces)
    if (drive) drives.push(drive)
    else ignored += 1
  }
  const unusedDrives: StorageDrive[] = []
  for (const item of Array.isArray(data.avail) ? data.avail : []) {
    const existing = isRecord(item) ? drives.find((drive) => drive.path === text(item.path)) : undefined
    const drive = existing || parseDrive(item, true, interfaces)
    if (drive) unusedDrives.push(drive)
    else ignored += 1
  }
  drives.sort((left, right) => Number(right.isSystem) - Number(left.isSystem) || left.name.localeCompare(right.name, undefined, { numeric: true }))
  return { drives, unusedDrives, ignored }
}

const RAID_STATES: RaidPool['state'][] = ['healthy', 'degraded', 'rebuilding', 'errors', 'failed']

export function parseRaidPools(payload: unknown): RaidPool[] {
  const data = assertEnvelope(payload, 'RAID').data
  if (!Array.isArray(data)) return []
  return data.filter(isRecord).flatMap((item) => {
    const state = RAID_STATES.find((known) => known === item.state)
    if (!state || !text(item.id)) return []
    return [{
      id: text(item.id),
      name: text(item.name),
      kind: [text(item.kind), text(item.level)].filter(Boolean).join(' · '),
      state,
      progress: typeof item.progress === 'number' ? Math.min(100, Math.max(0, item.progress)) : undefined,
      disksTotal: bytes(item.disks_total),
      disksWorking: bytes(item.disks_working),
      message: text(item.message),
    }]
  })
}

export function parseMerges(payload: unknown): Pick<StorageMergeState, 'mountPoint' | 'sourceUuids'> {
  if (!isRecord(payload) || (payload.data !== undefined && payload.data !== null && !Array.isArray(payload.data))) {
    throw new Error(t('The storage service returned an unexpected merge response.'))
  }
  const merges = Array.isArray(payload.data) ? payload.data.filter(isRecord) : []
  const merge = merges.find((item) => text(item.mount_point) === MERGE_MOUNT_POINT) || merges[0]
  const sources = merge && Array.isArray(merge.source_volume_uuids)
    ? merge.source_volume_uuids.map(text).filter(Boolean)
    : []
  return { mountPoint: merge ? text(merge.mount_point) || MERGE_MOUNT_POINT : MERGE_MOUNT_POINT, sourceUuids: sources }
}

async function loadMerge(): Promise<StorageMergeState> {
  try {
    const payload = await apiRequest<unknown>(`/v2/local_storage/merge?mount_point=${encodeURIComponent(MERGE_MOUNT_POINT)}`)
    return { enabled: true, missingUuids: [], ...parseMerges(payload) }
  } catch (reason) {
    rethrowUnauthorized(reason)
    // 503 here means "no pool yet" as well as "no mergerfs": only the second
    // one also answers 503 for merge/init.
    const noPool = reason instanceof ApiError && reason.status === 503
    let installed = false
    let missing = false
    if (noPool) {
      try {
        await apiRequest<unknown>('/v2/local_storage/merge/init')
        installed = true
      } catch (initReason) {
        rethrowUnauthorized(initReason)
        missing = initReason instanceof ApiError && initReason.status === 503
      }
    }
    return {
      enabled: installed,
      unavailableReason: installed
        ? undefined
        : missing
          ? t('mergerfs is not installed on this system. Install the mergerfs package to merge storages.')
          : t('Merge status is temporarily unavailable.'),
      mountPoint: MERGE_MOUNT_POINT,
      sourceUuids: [],
      missingUuids: [],
    }
  }
}

export class LiveStorageService implements StorageService {
  async getSnapshot(): Promise<StorageSnapshot> {
    const [storageResult, disksResult, raidPools, merge] = await Promise.all([
      apiRequest<unknown>('/v1/storage?system=show').then((value) => ({ ok: true as const, value }), (reason: unknown) => ({ ok: false as const, reason })),
      apiRequest<unknown>('/v1/disks').then((value) => ({ ok: true as const, value }), (reason: unknown) => ({ ok: false as const, reason })),
      // Undefined means the list could not be read, which is not "no RAID".
      apiRequest<unknown>('/v1/disks/pools').then(parseRaidPools).catch((reason: unknown) => { rethrowUnauthorized(reason); return undefined }),
      loadMerge(),
    ])
    if (!storageResult.ok) rethrowUnauthorized(storageResult.reason)
    if (!disksResult.ok) rethrowUnauthorized(disksResult.reason)

    const warnings: string[] = []
    let storage: ReturnType<typeof parseStorageList> | undefined
    let storageError: unknown
    try {
      if (storageResult.ok) storage = parseStorageList(storageResult.value, merge.sourceUuids)
      else storageError = storageResult.reason
    } catch (reason) { storageError = reason }

    let disks: ReturnType<typeof parseDiskList> | undefined
    let disksError: unknown
    try {
      if (disksResult.ok) disks = parseDiskList(disksResult.value, storage?.interfaces)
      else disksError = disksResult.reason
    } catch (reason) { disksError = reason }

    if (!storage && !disks) {
      const reason = storageError instanceof Error ? storageError : disksError
      throw reason instanceof Error ? reason : new Error(t('Storage information is unavailable.'))
    }
    if (!storage) warnings.push(t('Storage volumes are temporarily unavailable. Capacity and storage actions are hidden until they load.'))
    if (!disks) warnings.push(t('Drive inventory is temporarily unavailable. Create Storage is disabled until drives load.'))
    if (!raidPools) warnings.push(t('The state of RAID arrays and pools is temporarily unavailable.'))
    const ignored = (storage?.ignored ?? 0) + (disks?.ignored ?? 0)
    if (ignored) warnings.push(ignored === 1 ? t('1 incomplete storage entry was ignored.') : t('{ignored} incomplete storage entries were ignored.', { ignored }))

    const volumes = storage?.volumes ?? []
    const knownUuids = new Set(volumes.map((volume) => volume.uuid).filter(Boolean))
    const mergeState: StorageMergeState = {
      ...merge,
      missingUuids: storage ? merge.sourceUuids.filter((uuid) => !knownUuids.has(uuid)) : [],
    }
    if (mergeState.missingUuids.length) {
      warnings.push(mergeState.missingUuids.length === 1 ? t('1 merged storage is missing. Reconnect the drive or update the merge.') : t('{count} merged storages are missing. Reconnect the drive or update the merge.', { count: mergeState.missingUuids.length }))
    }

    const size = volumes.reduce((sum, volume) => sum + volume.size, 0)
    const used = volumes.reduce((sum, volume) => sum + volume.used, 0)
    const available = volumes.reduce((sum, volume) => sum + volume.available, 0)
    return {
      source: 'live-local-storage',
      volumes,
      drives: disks?.drives ?? [],
      unusedDrives: disks?.unusedDrives ?? [],
      raidPools: raidPools ?? [],
      merge: mergeState,
      storageAvailable: Boolean(storage),
      drivesAvailable: Boolean(disks),
      totals: { size, used, available, percent: percentOf(used, size) },
      warnings,
      refreshedAt: new Date().toISOString(),
    }
  }

  async createStorage(request: CreateStorageRequest): Promise<void> {
    if (!request.drivePath.startsWith('/dev/')) throw new Error(t('Choose an unused drive.'))
    const response = await apiRequest<unknown>('/v1/storage', {
      method: 'POST',
      body: JSON.stringify({ path: request.drivePath, name: validStorageName(request.name), format: request.format }),
      timeoutMs: LONG_OPERATION_MS,
    })
    try {
      assertEnvelope(response, t('create storage'))
    } catch (reason) {
      const detail = reason instanceof Error ? reason.message.trim() : ''
      throw new Error(detail ? t('Some partitions could not be mounted: {names}', { names: detail.replace(/\n+/g, ', ') }) : t('The storage could not be created.'))
    }
  }

  async formatStorage(volume: StorageVolume): Promise<void> {
    if (volume.isSystem) throw new Error(t('The OS storage cannot be formatted.'))
    if (volume.merged) throw new Error(t('Remove this storage from the merge before formatting it.'))
    const response = await apiRequest<unknown>('/v1/storage', {
      method: 'PUT',
      body: JSON.stringify({ path: volume.path, volume: volume.mountPoint }),
      timeoutMs: LONG_OPERATION_MS,
    })
    assertEnvelope(response, t('format storage'))
  }

  async removeStorage(volume: StorageVolume): Promise<void> {
    if (volume.isSystem) throw new Error(t('The OS storage cannot be removed.'))
    if (volume.merged) throw new Error(t('Remove this storage from the merge before removing it.'))
    if (!volume.diskPath) throw new Error(t('The drive for this storage is not reported.'))
    const response = await apiRequest<unknown>('/v1/disks', {
      method: 'DELETE',
      body: JSON.stringify({ path: volume.diskPath }),
      timeoutMs: LONG_OPERATION_MS,
    })
    assertEnvelope(response, t('remove storage'))
  }

  /** Unmounts every file system on a USB drive and powers it down. */
  async ejectDrive(drive: StorageDrive): Promise<void> {
    const response = await apiRequest<unknown>('/v1/disks/usb', {
      method: 'DELETE',
      body: JSON.stringify({ path: drive.path }),
      timeoutMs: LONG_OPERATION_MS,
    }).catch((reason: unknown) => { throw asSentence(reason) })
    assertEnvelope(response, 'eject')
  }

  async mergeStorages(sourceUuids: string[]): Promise<void> {
    const uuids = [...new Set(sourceUuids.map((uuid) => uuid.trim()).filter(Boolean))]
    const status = await apiRequest<unknown>('/v2/local_storage/merge/init')
    if (!isRecord(status)) throw new Error(t('The storage service returned an unexpected merge status.'))
    if (status.data !== 'initialized') {
      await apiRequest('/v2/local_storage/merge/init', {
        method: 'POST',
        body: JSON.stringify({ mount_point: MERGE_MOUNT_POINT }),
        timeoutMs: LONG_OPERATION_MS,
      })
    }
    await apiRequest('/v2/local_storage/merge', {
      method: 'POST',
      body: JSON.stringify({ fstype: 'fuse.mergerfs', mount_point: MERGE_MOUNT_POINT, source_volume_uuids: uuids }),
      timeoutMs: LONG_OPERATION_MS,
    })
  }
}

export const storageService: StorageService = new LiveStorageService()
