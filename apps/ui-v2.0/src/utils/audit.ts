import type { AuditEntry, AuditResult } from '@/services/audit'
import { dateLocale, t } from '@/i18n'

/** What each action is called on screen. The names are set in pkg/platform/audit.go. */
const ACTIONS: Record<string, string> = {
  'user.login': t('Sign-in'),
  'user.create': t('Create account'),
  'user.update': t('Change profile'),
  'user.password': t('Change password'),
  'user.delete': t('Delete account'),
  'user.access': t('Change role or status'),
  'user.password_reset': t('Reset password'),
  'session.revoke': t('Sign someone out'),
  'invite.create': t('Invite someone'),
  'invite.renew': t('Make a new invitation link'),
  'invite.revoke': t('Revoke invitation'),
  'invite.accept': t('Accept invitation'),
  'share.create': t('Share folder'),
  'share.delete': t('Stop sharing folder'),
  'share.password': t('Change share password'),
  'share.recycle_bin': t('Change recycle bin settings'),
  'share.recycle_delete': t('Delete files from recycle bin'),
  'storage.network_add': t('Connect network folder'),
  'storage.network_remove': t('Disconnect network folder'),
  'storage.cloud_add': t('Connect cloud drive'),
  'storage.cloud_remove': t('Disconnect cloud drive'),
  'storage.create': t('Add storage'),
  'storage.format': t('Format storage'),
  'storage.remove': t('Remove storage'),
  'storage.mount': t('Mount volume'),
  'storage.unmount': t('Unmount disk'),
  'storage.usb_auto_mount': t('Set USB auto-mount'),
  'storage.pool_change': t('Change storage pool'),
  'app.install': t('Install app'),
  'app.settings': t('Change app settings'),
  'app.update': t('Update app'),
  'app.remove': t('Remove app'),
  'app.state': t('Start or stop app'),
  'app.convert': t('Convert container to app'),
  'app.terminal': t('Open app terminal'),
  'app.source_add': t('Add app source'),
  'app.source_remove': t('Remove app source'),
  'system.update': t('Update 6DAiNAS-OS'),
  'system.shutdown': t('Shut down'),
  'system.restart': t('Restart'),
  'system.service_restart': t('Restart service'),
  'system.terminal': t('Open terminal'),
  'system.port': t('Change web port'),
  'system.alerts': t('Change alert delivery'),
  'system.backup': t('Back up configuration'),
  'system.backup_settings': t('Change backup settings'),
  'system.backup_download': t('Download backup'),
  'system.backup_upload': t('Upload backup'),
  'system.restore': t('Restore backup'),
  'audit.limit': t('Daily limit for failed and refused entries reached'),
}

export const AUDIT_GROUPS = [
  { id: '', name: t('All actions') },
  { id: 'user.', name: t('Sign-ins and accounts') },
  { id: 'invite.', name: t('Invitations') },
  { id: 'session.', name: t('Signing others out') },
  { id: 'share.', name: t('Shares') },
  { id: 'storage.', name: t('Storage') },
  { id: 'app.', name: t('Apps') },
  { id: 'system.', name: t('System') },
]

export const AUDIT_RESULTS: Record<AuditResult, { name: string; tone: 'ok' | 'info' | 'warn' | 'bad' }> = {
  ok: { name: t('Done'), tone: 'ok' },
  started: { name: t('Started'), tone: 'info' },
  refused: { name: t('Refused'), tone: 'warn' },
  failed: { name: t('Failed'), tone: 'bad' },
}

/** An action this version has no words for is shown as it is. */
export function auditAction(entry: AuditEntry): string {
  return ACTIONS[entry.action] ?? entry.action
}

export function auditUser(entry: AuditEntry): string {
  if (entry.user === 'system' && !entry.user_id) return t('System')
  return entry.user || (entry.user_id ? t('Account {user_id}', { user_id: entry.user_id }) : t('Not signed in'))
}

export function auditTime(entry: AuditEntry): string {
  return new Date(entry.time).toLocaleString(dateLocale(), { dateStyle: 'medium', timeStyle: 'medium' })
}
