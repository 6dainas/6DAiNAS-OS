import { apiRequest } from './http'

/** Accounts, sessions, roles and invitations: services/user-service/route/accounts.go. */

export interface Account {
  id: number
  username: string
  nickname?: string
  role: string
  status: 'active' | 'suspended'
  created_at: string
  last_login_at?: string
  sessions: number
  you: boolean
  can_change: boolean
}

export interface DeviceSession {
  id: string
  user_id: number
  username: string
  address: string
  /** The browser's or app's User-Agent. */
  client: string
  signed_in_at: string
  last_seen_at: string
  current: boolean
  can_revoke: boolean
}

export interface Role {
  id: string
  name: string
  about: string
  can: string[]
}

export interface RoleArea {
  id: string
  name: string
}

export type InvitationStatus = 'pending' | 'accepted' | 'revoked' | 'expired'

export interface Invitation {
  id: number
  role: string
  note: string
  status: InvitationStatus
  created_by: number
  created_at: string
  expires_at: string
  accepted_at?: string
}

/** The token is in this answer only. */
export interface NewInvitation {
  data: Invitation
  token: string
}

export interface InvitationPreview {
  role: string
  invited_by: string
  expires_at: string
}

const post = (body?: unknown): RequestInit => ({ method: 'POST', body: body === undefined ? undefined : JSON.stringify(body) })
const open = { auth: false, retryOnUnauthorized: false }

export const adminService = {
  accounts: async () => (await apiRequest<{ data: Account[] }>('/v2/users')).data,
  changeAccess: (id: number, change: { role?: string; status?: Account['status'] }) =>
    apiRequest<void>(`/v2/users/${id}`, { method: 'PATCH', body: JSON.stringify(change) }),
  resetPassword: async (id: number) =>
    (await apiRequest<{ data: { username: string; password: string } }>(`/v2/users/${id}/reset-password`, post())).data,
  signOutEverywhere: (id: number) => apiRequest<void>(`/v2/users/${id}/sessions`, { method: 'DELETE' }),
  deleteAccount: (id: number) => apiRequest<unknown>(`/v1/users/${id}`, { method: 'DELETE' }),

  sessions: async () => (await apiRequest<{ data: DeviceSession[] }>('/v2/sessions')).data,
  revokeSession: (id: string) => apiRequest<void>(`/v2/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  roles: () => apiRequest<{ data: Role[]; areas: RoleArea[] }>('/v2/roles'),

  invitations: async () => (await apiRequest<{ data: Invitation[] }>('/v2/invitations')).data,
  invite: (invitation: { role: string; note: string; hours: number }) => apiRequest<NewInvitation>('/v2/invitations', post(invitation)),
  renewInvitation: (id: number) => apiRequest<NewInvitation>(`/v2/invitations/${id}/renew`, post()),
  revokeInvitation: (id: number) => apiRequest<void>(`/v2/invitations/${id}`, { method: 'DELETE' }),

  // For the person invited, who has no account yet.
  previewInvitation: async (token: string) =>
    (await apiRequest<{ data: InvitationPreview }>('/v2/invitations/preview', { ...open, ...post({ token }) })).data,
  acceptInvitation: (token: string, username: string, password: string) =>
    apiRequest<unknown>('/v2/invitations/accept', { ...open, ...post({ token, username, password }) }),
}
