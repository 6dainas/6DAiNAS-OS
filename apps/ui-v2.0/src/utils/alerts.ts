import type { AlertSeverity, SystemAlert } from '@/types/alerts'

/** Severity as a shape and a word, never colour alone. */
export const SEVERITY: Record<AlertSeverity, { mark: string; name: string; tone: 'bad' | 'warn' | 'info' }> = {
  critical: { mark: '!', name: 'Critical', tone: 'bad' },
  warning: { mark: '▲', name: 'Warning', tone: 'warn' },
  info: { mark: 'i', name: 'Info', tone: 'info' },
}

export const TOPICS: Record<SystemAlert['category'], string> = {
  applications: 'Apps',
  storage: 'Storage',
  system: 'System',
  event: 'Events',
}

/** The page where the thing an alert is about can be seen or fixed. */
export function alertDestination(alert: SystemAlert): { label: string; href: string } | null {
  if (alert.category === 'applications') return { label: 'Apps', href: '/ui-v2/#/apps' }
  if (alert.category === 'storage') return { label: 'Storage', href: '/ui-v2/#/storage' }
  if (alert.category === 'system') return { label: 'Analytics', href: '/ui-v2/#/analytics' }
  return null
}

/** "Now" for a condition that holds at this moment, otherwise how long ago the event was stored. */
export function alertWhen(alert: SystemAlert, now = Date.now()): string {
  if (alert.source === 'derived-current') return 'Now'
  const timestamp = Date.parse(alert.timestamp)
  if (!Number.isFinite(timestamp)) return 'Time not reported'
  const seconds = Math.max(0, Math.floor((now - timestamp) / 1000))
  if (seconds < 60) return 'Just now'
  if (seconds < 3600) return `${Math.floor(seconds / 60)} min ago`
  if (seconds < 86_400) return `${Math.floor(seconds / 3600)} h ago`
  return new Date(timestamp).toLocaleDateString()
}
