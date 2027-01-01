import { apiRequest } from './http'
import { t } from '@/i18n'

/** One file that was deleted over the network from a shared folder. */
export interface RecycledFile {
  folder: string
  path: string
  name: string
  /** Where the file was, and where Restore puts it. */
  original: string
  size: number
  deletedAt: string
}

export interface RecycleBinSnapshot {
  /** Days a file is kept; 0 keeps it until the bin is emptied. */
  retentionDays: number
  total: number
  totalSize: number
  /** Last deleted first. The server lists the newest 1000. */
  files: RecycledFile[]
  /** False when Samba's recycle module is missing, so nothing new gets here. */
  available: boolean
  /** True when the bin of some shared folder could not be read. */
  incomplete: boolean
}

export interface RecycleBinResult { path: string; restored?: string; error?: string }

interface Envelope<T> { success?: number; message?: string; data: T }
interface ListingPayload {
  retention_days?: number
  total?: number
  total_size?: number
  available?: boolean
  incomplete?: boolean
  items?: Array<{ folder?: string; path?: string; name?: string; original?: string; size?: number; deleted?: string }> | null
}

const ROOT = '/v1/samba/recycle-bin'
const CONFIRMATION = 'DELETE PERMANENTLY'
const LONG = 120_000

async function request<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  const response = await apiRequest<Envelope<T>>(path, { method, timeoutMs: LONG, ...(body === undefined ? {} : { body: JSON.stringify(body) }) })
  if (response.success !== undefined && response.success !== 200) throw new Error(response.message || t('The recycle bin did not answer.'))
  return response.data
}

const refs = (files: RecycledFile[]) => files.map(({ folder, path }) => ({ folder, path }))

export class LiveRecycleBinService {
  async list(): Promise<RecycleBinSnapshot> {
    const data = await request<ListingPayload>(ROOT)
    const files = (data?.items ?? []).flatMap((item) => (item.folder && item.path && item.name && item.original
      ? [{ folder: item.folder, path: item.path, name: item.name, original: item.original, size: item.size ?? 0, deletedAt: item.deleted ?? '' }]
      : []))
    return {
      retentionDays: data?.retention_days ?? 0, total: data?.total ?? files.length, totalSize: data?.total_size ?? 0,
      files, available: data?.available === true, incomplete: data?.incomplete === true,
    }
  }

  async setRetention(days: number): Promise<void> {
    await request(ROOT, 'PUT', { retention_days: days })
  }

  /** Puts files back where they were. One result per file; nothing is overwritten. */
  async restore(files: RecycledFile[]): Promise<RecycleBinResult[]> {
    return (await request<RecycleBinResult[] | null>(`${ROOT}/restore`, 'POST', { items: refs(files) })) ?? []
  }

  async deletePermanently(files: RecycledFile[]): Promise<RecycleBinResult[]> {
    return (await request<RecycleBinResult[] | null>(`${ROOT}/delete`, 'POST', { items: refs(files), confirmation: CONFIRMATION })) ?? []
  }

  async empty(): Promise<void> {
    await request(`${ROOT}/delete`, 'POST', { all: true, confirmation: CONFIRMATION })
  }
}

export const recycleBinService = new LiveRecycleBinService()
