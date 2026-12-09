import type { DashboardSnapshot } from '@/types/dashboard'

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
  storage: { label: 'Open Storage', href: '/ui-v2/#/storage' },
  apps: { label: 'Open Apps', href: '/ui-v2/#/apps' },
  metrics: { label: 'Open Analytics', href: '/ui-v2/#/analytics' },
}

export function attentionTopic(text: string): AttentionTopic {
  if (/storage|disk|drive|capacity/i.test(text)) return 'storage'
  if (/\bapp|application|container/i.test(text)) return 'apps'
  return 'metrics'
}

export function attentionItems(snapshot: DashboardSnapshot): AttentionItem[] {
  const items: AttentionItem[] = []

  snapshot.warnings.forEach((warning, index) => {
    items.push({
      id: `source-${index}`,
      level: 'warn',
      title: warning,
      detail: 'The numbers that depend on it show as unavailable.',
      action: { label: 'Try again', refresh: true },
    })
  })

  const covered = new Set<AttentionTopic>()
  for (const insight of snapshot.insights) {
    if (!/^review\b/i.test(insight.action)) continue
    const topic = insight.icon === 'storage' ? 'storage' : insight.icon === 'apps' ? 'apps' : attentionTopic(insight.title)
    covered.add(topic)
    items.push({ id: `insight-${insight.id}`, level: 'warn', title: insight.title, detail: insight.description, action: TOPIC_ACTIONS[topic] })
  }

  for (const check of snapshot.health.checks) {
    // A check that could not load is already listed as a source that did not answer.
    if (!check.available || check.healthy) continue
    const topic = attentionTopic(check.label)
    if (covered.has(topic)) continue
    items.push({
      id: `check-${check.label}`,
      level: /temperature/i.test(check.label) ? 'bad' : 'warn',
      title: check.label,
      action: TOPIC_ACTIONS[topic],
    })
  }

  return items
}

/** Good morning before noon, Good afternoon before 17:00, Good evening after. */
export function greetingFor(date: Date): string {
  const hour = date.getHours()
  return hour < 12 ? 'Good morning' : hour < 17 ? 'Good afternoon' : 'Good evening'
}

/** The one line under the greeting. */
export function dashboardSummary(snapshot: DashboardSnapshot, itemCount: number): string {
  const lead = snapshot.warnings.length ? 'Some live data did not load.' : 'Everything is running.'
  if (!itemCount) return snapshot.warnings.length ? lead : `${lead} Nothing needs you right now.`
  return `${lead} ${itemCount} item${itemCount === 1 ? '' : 's'} need${itemCount === 1 ? 's' : ''} a look.`
}
