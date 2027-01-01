import { ApiError, apiRequest, apiUrl } from './http'
import type { FileEntry, FileKind, FileSnapshot, FileStorage, ShareAccount, TextFile } from '@/types/files'
import { isRemotePath } from '@/utils/remote-path'
import { t } from '@/i18n'

interface ApiEnvelope<T> { success?: number; message?: string; data: T }
interface DirectoryPayload { content?: DirectoryEntryPayload[]; total?: number }
interface DirectoryEntryPayload {
  name?: string
  path?: string
  is_dir?: boolean
  size?: string | number
  modified?: string
  date?: string
  extensions?: { share?: { shared?: string | boolean; id?: string | number } } | null
  shared?: boolean
  share_id?: string | number
}
interface StorageGroupPayload {
  children?: Array<{ size?: string | number; used?: string | number; avail?: string | number }>
}

const DATA_ROOT = '/DATA'
const imageExtensions = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg', 'bmp', 'tiff'])
const videoExtensions = new Set(['mp4', 'mkv', 'webm', 'mov', 'avi', 'm4v'])
const audioExtensions = new Set(['mp3', 'flac', 'wav', 'm4a', 'aac', 'ogg', 'opus'])
const documentExtensions = new Set(['pdf', 'doc', 'docx', 'xls', 'xlsx', 'csv', 'ppt', 'pptx', 'txt', 'md'])
const archiveExtensions = new Set(['zip', 'tar', 'gz', 'tgz', '7z', 'rar', 'xz'])
const codeExtensions = new Set(['js', 'ts', 'vue', 'go', 'py', 'rs', 'java', 'css', 'html', 'json', 'yaml', 'yml', 'toml', 'sh'])

function numeric(value: unknown): number {
  const number = typeof value === 'number' ? value : Number(value)
  return Number.isFinite(number) && number >= 0 ? number : 0
}

export function assertDataPath(value: string): string {
  if (typeof value !== 'string' || value.includes('\0') || value.includes('\\')) throw new Error(t('Invalid file path.'))
  const normalized = value.replace(/\/{2,}/g, '/').replace(/\/$/, '') || '/'
  const segments = normalized.split('/')
  if (segments.some((segment, index) => index > 0 && (segment === '.' || segment === '..' || segment.startsWith('.')))) {
    throw new Error(t('Hidden and traversal paths are not allowed.'))
  }
  if (normalized !== DATA_ROOT && !normalized.startsWith(`${DATA_ROOT}/`) && !isRemotePath(normalized)) throw new Error(t('File Manager is restricted to /DATA.'))
  return normalized
}

export function validEntryName(value: string): string {
  const name = value.trim()
  if (!name || name === '.' || name === '..' || name.startsWith('.') || name.length > 255
    || /[\\/\0]/.test(name) || /[\u0000-\u001f\u007f]/.test(name)) {
    throw new Error(t('Use a visible name up to 255 characters without slashes or control characters.'))
  }
  return name
}

export function joinDataPath(parent: string, name: string): string {
  return assertDataPath(`${assertDataPath(parent)}/${validEntryName(name)}`)
}

function kindFor(name: string, isDirectory: boolean): FileKind {
  if (isDirectory) return 'folder'
  const extension = name.includes('.') ? name.split('.').pop()?.toLocaleLowerCase() || '' : ''
  if (imageExtensions.has(extension)) return 'image'
  if (videoExtensions.has(extension)) return 'video'
  if (audioExtensions.has(extension)) return 'audio'
  if (documentExtensions.has(extension)) return 'document'
  if (archiveExtensions.has(extension)) return 'archive'
  if (codeExtensions.has(extension)) return 'code'
  return 'file'
}

function normalizeEntry(entry: DirectoryEntryPayload): FileEntry | undefined {
  if (!entry.name || entry.name.startsWith('.') || !entry.path) return undefined
  let path: string
  try { path = assertDataPath(entry.path) } catch { return undefined }
  const expectedName = path.split('/').pop()
  if (expectedName !== entry.name) return undefined
  const share = entry.extensions?.share
  const shareId = Math.round(numeric(entry.share_id ?? share?.id)) || undefined
  const shared = entry.shared === true || share?.shared === true || share?.shared === 'true' || Boolean(shareId)
  const modified = entry.modified || entry.date || ''
  return {
    name: entry.name, path, isDirectory: entry.is_dir === true, size: numeric(entry.size),
    // Go's zero time means the server did not look.
    modifiedAt: Number.isFinite(Date.parse(modified)) && !modified.startsWith('0001-') ? new Date(modified).toISOString() : '',
    kind: kindFor(entry.name, entry.is_dir === true), shared, shareId,
  }
}

function assertSuccess(response: { success?: number; message?: string }): void {
  if (response.success !== undefined && response.success !== 200) throw new Error(response.message || t('The file operation failed.'))
}

interface DirectoryResult { entries: FileEntry[]; hardened: boolean; available: boolean }

async function listDirectory(path: string): Promise<DirectoryResult> {
  const safePath = assertDataPath(path)
  let response: ApiEnvelope<DirectoryPayload>
  let hardened = true
  try {
    response = await apiRequest<ApiEnvelope<DirectoryPayload>>(`/v1/file-manager?path=${encodeURIComponent(safePath)}`)
  } catch (error) {
    if (!(error instanceof ApiError) || error.status !== 404) throw error
    return { entries: [], hardened: false, available: false }
  }
  assertSuccess(response)
  return {
    entries: (response.data?.content ?? []).map(normalizeEntry).filter((entry): entry is FileEntry => Boolean(entry)),
    hardened,
    available: true,
  }
}

function storageFrom(groups: StorageGroupPayload[]): FileStorage | undefined {
  const volumes = groups.flatMap((group) => group.children ?? [])
  const total = volumes.reduce((sum, volume) => sum + numeric(volume.size), 0)
  if (!total) return undefined
  const used = volumes.reduce((sum, volume) => sum + numeric(volume.used), 0)
  const available = volumes.reduce((sum, volume) => sum + numeric(volume.avail), 0)
  return { used, total, available, percent: Math.min(100, Math.max(0, (used / total) * 100)) }
}

/** Plain-English messages for the SMB share errors the core API returns. */
function shareError(error: unknown, name: string): Error {
  const message = error instanceof Error ? error.message : ''
  if (/share name already exists/i.test(message)) {
    return new Error(t('Another shared folder is already called “{name}”. Rename this folder, or stop sharing the other one first.', { name }))
  }
  if (/share already exists/i.test(message)) return new Error(t('“{name}” is already shared.', { name }))
  if (/directory does not exist/i.test(message)) return new Error(t('“{name}” is no longer on this NAS. Refresh and try again.', { name }))
  if (/not allowed/i.test(message)) return new Error(t('“{name}” cannot be shared: its name or location is not allowed.', { name }))
  return error instanceof Error ? error : new Error(t('The folder could not be shared.'))
}

/** Big files get more time: two minutes, plus one second for every megabyte. */
export function uploadTimeoutMs(bytes: number): number {
  return 120_000 + Math.ceil(Math.max(0, bytes) / 1_048_576) * 1_000
}

function safeDownloadName(entries: FileEntry[]): string {
  if (entries.length === 1 && !entries[0].isDirectory) return entries[0].name
  if (entries.length === 1) return `${entries[0].name}.zip`
  return '6dainas-files.zip'
}

export class LiveFilesService {
  async getSnapshot(path = DATA_ROOT): Promise<FileSnapshot> {
    const currentPath = assertDataPath(path)
    const [entriesResult, rootResult, storageResult] = await Promise.allSettled([
      listDirectory(currentPath),
      currentPath === DATA_ROOT ? Promise.resolve(undefined) : listDirectory(DATA_ROOT),
      apiRequest<ApiEnvelope<StorageGroupPayload[]>>('/v1/storage?system=show'),
    ] as const)
    const warnings: string[] = []
    if (entriesResult.status === 'rejected' && entriesResult.reason instanceof ApiError && entriesResult.reason.status === 401) throw entriesResult.reason
    const directoryResult: DirectoryResult = entriesResult.status === 'fulfilled'
      ? entriesResult.value
      : { entries: [], hardened: false, available: false }
    if (entriesResult.status === 'rejected') warnings.push(t('Directory data is temporarily unavailable. No empty-folder claim is being made.'))
    let rootEntries = directoryResult.entries
    let hardenedOperationsAvailable = directoryResult.hardened
    if (rootResult.status === 'fulfilled' && rootResult.value) {
      rootEntries = rootResult.value.entries
      hardenedOperationsAvailable = hardenedOperationsAvailable && rootResult.value.hardened
    }
    else if (rootResult.status === 'rejected') {
      if (rootResult.reason instanceof ApiError && rootResult.reason.status === 401) throw rootResult.reason
      warnings.push(t('Root shortcuts are temporarily unavailable.'))
    }
    let storage: FileStorage | undefined
    if (storageResult.status === 'fulfilled') storage = storageFrom(storageResult.value.data ?? [])
    else {
      if (storageResult.reason instanceof ApiError && storageResult.reason.status === 401) throw storageResult.reason
      warnings.push(t('Storage capacity is temporarily unavailable.'))
    }
    if (!hardenedOperationsAvailable) {
      warnings.unshift(t('The hardened File Manager service is not installed on this machine. Files remain hidden and all operations are disabled until the core service is upgraded.'))
    }
    return {
      source: 'live-local-files', currentPath, entries: directoryResult.entries,
      rootFolders: rootEntries.filter((entry) => entry.isDirectory), storage,
      directoryAvailable: directoryResult.available, hardenedOperationsAvailable, warnings,
      refreshedAt: new Date().toISOString(),
    }
  }

  async createFolder(parent: string, name: string): Promise<void> {
    const response = await apiRequest<ApiEnvelope<unknown>>('/v1/file-manager/folder', {
      method: 'POST', body: JSON.stringify({ parent: assertDataPath(parent), name: validEntryName(name) }),
    })
    assertSuccess(response)
  }

  async rename(entry: FileEntry, name: string): Promise<void> {
    if (entry.shared) throw new Error(t('Remove the SMB share before renaming this item.'))
    const response = await apiRequest<ApiEnvelope<unknown>>('/v1/file-manager/name', {
      method: 'PUT', body: JSON.stringify({ path: assertDataPath(entry.path), name: validEntryName(name) }),
    })
    assertSuccess(response)
  }

  async operate(type: 'copy' | 'move', entries: FileEntry[], destination: string): Promise<void> {
    if (!entries.length) throw new Error(t('Select at least one item.'))
    if (type === 'move' && entries.some((entry) => entry.shared)) throw new Error(t('Remove SMB shares before moving shared items.'))
    const safeDestination = assertDataPath(destination)
    if (entries.some((entry) => safeDestination === entry.path || safeDestination.startsWith(`${entry.path}/`))) {
      throw new Error(t('A folder cannot be copied or moved inside itself.'))
    }
    const response = await apiRequest<ApiEnvelope<unknown>>('/v1/file-manager/operate', {
      method: 'POST',
      body: JSON.stringify({ type, paths: entries.map((entry) => assertDataPath(entry.path)), destination: safeDestination }),
    })
    assertSuccess(response)
  }

  async deletePermanently(entries: FileEntry[]): Promise<void> {
    if (!entries.length) throw new Error(t('Select at least one item.'))
    if (entries.some((entry) => entry.shared)) throw new Error(t('Remove SMB shares before deleting shared items.'))
    const response = await apiRequest<ApiEnvelope<unknown>>('/v1/file-manager/permanent-delete', {
      method: 'POST', body: JSON.stringify({ paths: entries.map((entry) => assertDataPath(entry.path)), confirmation: 'DELETE PERMANENTLY' }),
    })
    assertSuccess(response)
  }

  async upload(parent: string, file: File): Promise<void> {
    const path = assertDataPath(parent)
    const filename = validEntryName(file.name)
    const form = new FormData()
    form.append('parent', path)
    form.append('file', file, filename)
    const response = await apiRequest<ApiEnvelope<unknown>>('/v1/file-manager/upload', {
      method: 'POST', body: form, timeoutMs: uploadTimeoutMs(file.size),
    })
    assertSuccess(response)
  }

  /**
   * Creates an empty file. The upload endpoint creates the file exclusively,
   * so an existing name is refused rather than overwritten.
   */
  async createFile(parent: string, name: string): Promise<void> {
    await this.upload(parent, new File([], validEntryName(name), { type: 'text/plain' }))
  }

  /**
   * Shares a folder on the network over SMB (Samba), as the classic
   * dashboard does. The share is private: computers sign in with the share
   * account from getShareAccount().
   */
  async shareFolder(entry: FileEntry): Promise<void> {
    if (!entry.isDirectory) throw new Error(t('Only folders can be shared on the network.'))
    if (isRemotePath(entry.path)) throw new Error(t('This folder is on another computer. Share it from there.'))
    if (entry.shared) throw new Error(t('“{name}” is already shared.', { name: entry.name }))
    let response: ApiEnvelope<unknown>
    try {
      response = await apiRequest<ApiEnvelope<unknown>>('/v1/samba/shares', {
        method: 'POST', body: JSON.stringify([{ path: assertDataPath(entry.path), anonymous: false }]),
      })
      assertSuccess(response)
    } catch (error) {
      throw shareError(error, entry.name)
    }
  }

  /** Stops sharing a folder. The folder and its files stay where they are. */
  async stopSharing(entry: FileEntry): Promise<void> {
    if (!entry.shared || !entry.shareId) throw new Error(t('“{name}” is not shared.', { name: entry.name }))
    const response = await apiRequest<ApiEnvelope<unknown>>(`/v1/samba/shares/${encodeURIComponent(String(entry.shareId))}`, { method: 'DELETE' })
    assertSuccess(response)
  }

  /** The account computers sign in with when they open a shared folder. */
  async getShareAccount(): Promise<ShareAccount> {
    const response = await apiRequest<ApiEnvelope<Partial<ShareAccount>>>('/v1/samba/credentials')
    assertSuccess(response)
    const { username, password } = response.data ?? {}
    if (typeof username !== 'string' || !username || typeof password !== 'string') throw new Error(t('The share account was not reported.'))
    return { username, password }
  }

  /** Sets the share account password. An empty password makes the NAS pick a new random one. */
  async setSharePassword(password: string): Promise<ShareAccount> {
    if (password && (password.length < 8 || password.length > 64 || /[\u0000-\u001f\u007f]/.test(password))) {
      throw new Error(t('Use 8 to 64 characters, or leave it empty to get a new random password.'))
    }
    const response = await apiRequest<ApiEnvelope<Partial<ShareAccount>>>('/v1/samba/credentials', {
      method: 'PUT', body: JSON.stringify({ password }),
    })
    assertSuccess(response)
    const { username, password: saved } = response.data ?? {}
    if (typeof username !== 'string' || typeof saved !== 'string') throw new Error(t('The new password was not confirmed. Try again.'))
    return { username, password: saved }
  }

  /** The content of a PDF or Office file. */
  async readBytes(entry: FileEntry): Promise<ArrayBuffer> {
    const { blob } = await this.download([entry])
    return blob.arrayBuffer()
  }

  /** The text of a file, and the version a save has to start from. */
  async readText(entry: FileEntry): Promise<TextFile> {
    const response = await apiRequest<ApiEnvelope<Partial<TextFile>>>(`/v1/file-manager/content?path=${encodeURIComponent(assertDataPath(entry.path))}`)
    assertSuccess(response)
    const { content, version } = response.data ?? {}
    if (typeof content !== 'string' || typeof version !== 'string') throw new Error(t('The text of this file was not reported.'))
    return { content, version }
  }

  /** Saves a text file and returns its new version. Rejects with status 409 if the file changed since `version`. */
  async saveText(entry: FileEntry, content: string, version: string): Promise<string> {
    const response = await apiRequest<ApiEnvelope<{ version?: string }>>('/v1/file-manager/content', {
      method: 'PUT', body: JSON.stringify({ path: assertDataPath(entry.path), content, version }), timeoutMs: 60_000,
    })
    assertSuccess(response)
    if (!response.data?.version) throw new Error(t('The save was not confirmed. Close the file and open it again to check it.'))
    return response.data.version
  }

  async download(entries: FileEntry[]): Promise<{ blob: Blob; filename: string }> {
    if (entries.length !== 1 || entries[0].isDirectory) throw new Error(t('Safe download currently supports one file at a time.'))
    const path = `/v1/file-manager/download?path=${encodeURIComponent(assertDataPath(entries[0].path))}`
    const blob = await apiRequest<Blob>(path, { responseType: 'blob', timeoutMs: 120_000 })
    return { blob, filename: safeDownloadName(entries) }
  }
}

/**
 * The address of a picture, video or sound for an <img>, <video> or <audio>.
 * The browser signs in with the session cookie there. Opened as a page, the
 * same address only downloads the file, so nothing in it can run.
 */
export function mediaUrl(entry: FileEntry): string {
  return apiUrl(`/v3/file?path=${encodeURIComponent(assertDataPath(entry.path))}`)
}

export const filesService = new LiveFilesService()
