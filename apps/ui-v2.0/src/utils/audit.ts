import type { AuditEntry, AuditResult } from '@/services/audit'

/** What each action is called on screen. The names are set in pkg/platform/audit.go. */
const ACTIONS: Record<string, string> = {
  'user.login': 'Sign-in',
  'user.create': 'Create account',
  'user.update': 'Change profile',
  'user.password': 'Change password',
  'user.delete': 'Delete account',
  'user.access': 'Change role or status',
  'user.password_reset': 'Reset password',
  'session.revoke': 'Sign someone out',
  'invite.create': 'Invite someone',
  'invite.renew': 'Make a new invitation link',
  'invite.revoke': 'Revoke invitation',
  'invite.accept': 'Accept invitation',
  'share.create': 'Share folder',
  'share.delete': 'Stop sharing folder',
  'share.password': 'Change share password',
  'share.recycle_bin': 'Change recycle bin settings',
  'share.recycle_delete': 'Delete files from recycle bin',
  'storage.network_add': 'Connect network folder',
  'storage.network_remove': 'Disconnect network folder',
  'storage.cloud_add': 'Connect cloud drive',
  'storage.cloud_remove': 'Disconnect cloud drive',
  'storage.create': 'Add storage',
  'storage.format': 'Format storage',
  'storage.remove': 'Remove storage',
  'storage.mount': 'Mount volume',
  'storage.unmount': 'Unmount disk',
  'storage.usb_auto_mount': 'Set USB auto-mount',
  'storage.pool_change': 'Change storage pool',
  'app.install': 'Install app',
  'app.settings': 'Change app settings',
  'app.update': 'Update app',
  'app.remove': 'Remove app',
  'app.state': 'Start or stop app',
  'app.convert': 'Convert container to app',
  'app.terminal': 'Open app terminal',
  'app.source_add': 'Add app source',
  'app.source_remove': 'Remove app source',
  'system.update': 'Update 6DAiNAS-OS',
  'system.shutdown': 'Shut down',
  'system.restart': 'Restart',
  'system.service_restart': 'Restart service',
  'system.terminal': 'Open terminal',
  'system.port': 'Change web port',
  'system.alerts': 'Change alert delivery',
  'system.backup': 'Back up configuration',
  'system.backup_settings': 'Change backup settings',
  'system.backup_download': 'Download backup',
  'system.backup_upload': 'Upload backup',
  'system.restore': 'Restore backup',
  'audit.limit': 'Daily limit for failed and refused entries reached',
}

export const AUDIT_GROUPS = [
  { id: '', name: 'All actions' },
  { id: 'user.', name: 'Sign-ins and accounts' },
  { id: 'invite.', name: 'Invitations' },
  { id: 'session.', name: 'Signing others out' },
  { id: 'share.', name: 'Shares' },
  { id: 'storage.', name: 'Storage' },
  { id: 'app.', name: 'Apps' },
  { id: 'system.', name: 'System' },
]

export const AUDIT_RESULTS: Record<AuditResult, { name: string; tone: 'ok' | 'info' | 'warn' | 'bad' }> = {
  ok: { name: 'Done', tone: 'ok' },
  started: { name: 'Started', tone: 'info' },
  refused: { name: 'Refused', tone: 'warn' },
  failed: { name: 'Failed', tone: 'bad' },
}

/** An action this version has no words for is shown as it is. */
export function auditAction(entry: AuditEntry): string {
  return ACTIONS[entry.action] ?? entry.action
}

export function auditUser(entry: AuditEntry): string {
  if (entry.user === 'system' && !entry.user_id) return 'System'
  return entry.user || (entry.user_id ? `Account ${entry.user_id}` : 'Not signed in')
}

export function auditTime(entry: AuditEntry): string {
  return new Date(entry.time).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'medium' })
}
