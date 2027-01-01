import type { InvitationStatus } from '@/services/admin'

export const INVITATION_STATES: Record<InvitationStatus, { name: string; tone: 'ok' | 'info' | 'warn' | 'muted' }> = {
  pending: { name: 'Waiting', tone: 'info' },
  accepted: { name: 'Accepted', tone: 'ok' },
  expired: { name: 'Expired', tone: 'warn' },
  revoked: { name: 'Revoked', tone: 'muted' },
}

export function shortTime(value?: string): string {
  return value ? new Date(value).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }) : 'Never'
}

/** The link someone opens to accept. The token is after the #, which browsers never send to a server. */
export function invitationLink(token: string, origin = window.location.origin): string {
  return `${origin}/ui-v2/#/invite/${token}`
}

/** 'Firefox on Windows' from a User-Agent, or its first word when it is not a browser. */
export function deviceName(client: string): string {
  if (!client) return 'Unknown device'
  const browser = [['Edg/', 'Edge'], ['OPR/', 'Opera'], ['Firefox/', 'Firefox'], ['FxiOS/', 'Firefox'], ['CriOS/', 'Chrome'], ['Chrome/', 'Chrome'], ['Safari/', 'Safari']]
    .find(([mark]) => client.includes(mark!))?.[1]
  // Android says Linux too, and iPhones say Mac OS X.
  const system = [['Android', 'Android'], ['iPhone', 'iPhone'], ['iPad', 'iPad'], ['Windows', 'Windows'], ['Mac OS X', 'macOS'], ['Linux', 'Linux']]
    .find(([mark]) => client.includes(mark!))?.[1]
  if (browser) return system ? `${browser} on ${system}` : browser
  return client.split(/[\s/]/)[0]!.slice(0, 40)
}

export function messageOf(reason: unknown, fallback: string): string {
  return reason instanceof Error && reason.message ? reason.message : fallback
}
