import type { DashboardSnapshot, HealthCheck } from '@/types/dashboard'
import { t } from '@/i18n'

/*
 * What the dashboard lists under "Needs attention", worked out from the data
 * the snapshot already carries: sources that did not answer, insights that
 * ask for a review, and failed health checks that no insight already covers.
 */

export type AttentionLevel = 'bad' | 'warn'
export type AttentionTopic = 'storage' | 'apps' | 'metrics'

export interface AttentionAction {
  label: string
  /** A page to open. Absent when the action is to load the data again. */
  href?: string
  refresh?: boolean
}

export interface AttentionItem {
  id: string
  level: AttentionLevel
  title: string
  detail?: string
  action: AttentionAction
}

const TOPIC_ACTIONS: Record<AttentionTopic, AttentionAction> = {
  storage: { label: t('Open Storage'), href: '/ui-v2/#/storage' },
  apps: { label: t('Open Apps'), href: '/ui-v2/#/apps' },
  metrics: { label: t('Open Analytics'), href: '/ui-v2/#/analytics' },
}

const CHECK_TOPICS: Record<HealthCheck['topic'], AttentionTopic> = { apps: 'apps', storage: 'storage', memory: 'metrics', temperature: 'metrics' }

export function attentionItems(snapshot: DashboardSnapshot): AttentionItem[] {
  const items: AttentionItem[] = []

  snapshot.warnings.forEach((warning, index) => {
    items.push({
      id: `source-${index}`,
      level: 'warn',
      title: warning,
      detail: t('The numbers that depend on it show as unavailable.'),
      action: { label: t('Try again'), refresh: true },
    })
  })

  const covered = new Set<AttentionTopic>()
  for (const insight of snapshot.insights) {
    if (!insight.needsReview) continue
    const topic = insight.icon === 'storage' ? 'storage' : insight.icon === 'apps' ? 'apps' : 'metrics'
    covered.add(topic)
    items.push({ id: `insight-${insight.id}`, level: 'warn', title: insight.title, detail: insight.description, action: TOPIC_ACTIONS[topic] })
  }

  for (const check of snapshot.health.checks) {
    // A check that could not load is already listed as a source that did not answer.
    if (!check.available || check.healthy) continue
    const topic = CHECK_TOPICS[check.topic]
    if (covered.has(topic)) continue
    items.push({
      id: `check-${check.label}`,
      level: check.topic === 'temperature' ? 'bad' : 'warn',
      title: check.label,
      action: TOPIC_ACTIONS[topic],
    })
  }

  return items
}

/** Good morning before noon, Good afternoon before 17:00, Good evening after. */
export function greetingFor(date: Date): string {
  const hour = date.getHours()
  return hour < 12 ? t('Good morning') : hour < 17 ? t('Good afternoon') : t('Good evening')
}

/** The one line under the greeting. */
export function dashboardSummary(snapshot: DashboardSnapshot, itemCount: number): string {
  const lead = snapshot.warnings.length ? t('Some live data did not load.') : t('Everything is running.')
  if (!itemCount) return snapshot.warnings.length ? lead : `${lead} ${t('Nothing needs you right now.')}`
  return `${lead} ${itemCount === 1 ? t('1 item needs a look.') : t('{itemCount} items need a look.', { itemCount })}`
}
