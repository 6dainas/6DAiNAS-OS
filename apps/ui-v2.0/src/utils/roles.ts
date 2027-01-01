import { t } from '@/i18n'
/** The roles of pkg/platform/roles.go. The NAS checks them; the screens only leave out what it would refuse. */
const NAMES: Record<string, string> = { owner: t('Owner'), admin: t('Admin'), member: t('Member'), guest: t('Guest') }

export function roleName(role?: string): string {
  const id = role?.trim().toLowerCase() ?? ''
  return NAMES[id] ?? role ?? ''
}

export function isAdminRole(role?: string): boolean {
  return ['owner', 'admin'].includes(role?.trim().toLowerCase() ?? '')
}
