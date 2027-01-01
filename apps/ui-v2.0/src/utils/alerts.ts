import type { AlertSeverity, SystemAlert } from '@/types/alerts'
import { dateLocale, t } from '@/i18n'

/** Severity as a shape and a word, never colour alone. */
export const SEVERITY: Record<AlertSeverity, { mark: string; name: string; tone: 'bad' | 'warn' | 'info' }> = {
  critical: { mark: '!', name: t('Critical'), tone: 'bad' },
  warning: { mark: '▲', name: t('Warning'), tone: 'warn' },
  info: { mark: 'i', name: t('Info'), tone: 'info' },
}

export const TOPICS: Record<SystemAlert['category'], string> = {
  applications: t('Apps'),
  storage: t('Storage'),
  system: t('System'),
  event: t('Events'),
}

/** The page where the thing an alert is about can be seen or fixed. */
export function alertDestination(alert: SystemAlert): { label: string; href: string } | null {
  if (alert.category === 'applications') return { label: t('Apps'), href: '/ui-v2/#/apps' }
  if (alert.category === 'storage') return { label: t('Storage'), href: '/ui-v2/#/storage' }
  if (alert.category === 'system') return { label: t('Analytics'), href: '/ui-v2/#/analytics' }
  return null
}

/** "Now" for a condition that holds at this moment, otherwise how long ago the event was stored. */
export function alertWhen(alert: SystemAlert, now = Date.now()): string {
  if (alert.source === 'derived-current') return t('Now')
  const timestamp = Date.parse(alert.timestamp)
  if (!Number.isFinite(timestamp)) return t('Time not reported')
  const seconds = Math.max(0, Math.floor((now - timestamp) / 1000))
  if (seconds < 60) return t('Just now')
  if (seconds < 3600) return t('{seconds} min ago', { seconds: Math.floor(seconds / 60) })
  if (seconds < 86_400) return t('{seconds} h ago', { seconds: Math.floor(seconds / 3600) })
  return new Date(timestamp).toLocaleDateString(dateLocale())
}
