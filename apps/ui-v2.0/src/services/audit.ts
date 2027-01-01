import { apiRequest } from './http'

export type AuditResult = 'ok' | 'started' | 'refused' | 'failed'

export interface AuditEntry {
  id: string
  time: string
  user_id?: number
  /** The account's name at the time. Missing when nobody was signed in. */
  user?: string
  address?: string
  action: string
  target?: string
  result: AuditResult
}

export interface AuditPage {
  data: AuditEntry[]
  /** Older entries match too. */
  more: boolean
  retention_days: number
}

export interface AuditFilter {
  /** An action group such as "user.", or "" for all. */
  action: string
  result: '' | AuditResult
}

export const auditService = {
  getPage(filter: AuditFilter, before = ''): Promise<AuditPage> {
    const query = new URLSearchParams()
    if (filter.action) query.set('action', filter.action)
    if (filter.result) query.set('result', filter.result)
    if (before) query.set('before', before)
    const text = query.toString()
    return apiRequest<AuditPage>(`/v2/audit${text ? `?${text}` : ''}`)
  },
}
